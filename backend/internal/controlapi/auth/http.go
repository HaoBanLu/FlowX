package auth

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

type Handler struct{ service *Service }

const accessTokenCookie = "flowx_access_token"

func CurrentUser(c *gin.Context) User { return c.MustGet("auth_user").(User) }

func NewHandler(service *Service) *Handler { return &Handler{service: service} }

func (h *Handler) Register(r *gin.RouterGroup) {
	r.POST("/auth/login", h.login)
	r.POST("/auth/logout", h.logout)
	authed := r.Group("")
	authed.Use(h.Middleware())
	authed.GET("/auth/me", h.me)
	authed.PATCH("/auth/profile", h.updateProfile)
	authed.GET("/auth/sessions", h.sessions)
	authed.DELETE("/auth/sessions/others", h.revokeOtherSessions)
	authed.GET("/auth/menus", h.menus)
	authed.GET("/audit-logs", h.RequireRoles("admin"), h.auditLogs)
}

func (h *Handler) updateProfile(c *gin.Context) {
	user := CurrentUser(c)
	var input struct {
		DisplayName     string `json:"display_name" binding:"required,max=100"`
		CurrentPassword string `json:"current_password" binding:"omitempty,max=128"`
		NewPassword     string `json:"new_password" binding:"omitempty,min=12,max=128"`
	}
	if c.ShouldBindJSON(&input) != nil || (input.NewPassword != "" && input.CurrentPassword == "") {
		c.JSON(http.StatusBadRequest, gin.H{"code": "INVALID_ARGUMENT"})
		return
	}
	if err := h.service.UpdateProfile(c, user.ID, strings.TrimSpace(input.DisplayName), input.CurrentPassword, input.NewPassword); errors.Is(err, ErrInvalidCredentials) {
		c.JSON(http.StatusUnauthorized, gin.H{"code": "CURRENT_PASSWORD_INVALID"})
		return
	} else if err != nil {
		c.JSON(http.StatusConflict, gin.H{"code": "PROFILE_UPDATE_FAILED"})
		return
	}
	_ = h.service.WriteAudit(c, &user.ID, "auth.profile_updated", "user", user.ID.String())
	c.JSON(http.StatusOK, gin.H{"code": "OK"})
}

func (h *Handler) login(c *gin.Context) {
	var input struct {
		Username string `json:"username" binding:"required,max=64"`
		Password string `json:"password" binding:"required,max=128"`
		Remember bool   `json:"remember"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": "INVALID_ARGUMENT"})
		return
	}
	token, user, err := h.service.Login(c, input.Username, input.Password)
	if errors.Is(err, ErrInvalidCredentials) {
		_ = h.service.WriteAudit(c, nil, "auth.login_failed", "user", input.Username)
		c.JSON(http.StatusUnauthorized, gin.H{"code": "INVALID_CREDENTIALS"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": "INTERNAL_ERROR"})
		return
	}
	_ = h.service.WriteAudit(c, &user.ID, "auth.login_succeeded", "user", user.ID.String())
	h.service.SetSessionUserAgent(c, user.SessionID, c.GetHeader("User-Agent"))
	maxAge := 0
	if input.Remember {
		maxAge = int((30 * 24 * time.Hour).Seconds())
	}
	c.SetSameSite(http.SameSiteStrictMode)
	c.SetCookie(accessTokenCookie, token, maxAge, "/", "", requestIsHTTPS(c), true)
	c.JSON(http.StatusOK, gin.H{"code": "OK", "data": gin.H{"access_token": token, "token_type": "Bearer", "user": user}})
}

func (h *Handler) logout(c *gin.Context) {
	header := c.GetHeader("Authorization")
	token := strings.TrimPrefix(header, "Bearer ")
	if !strings.HasPrefix(header, "Bearer ") {
		token, _ = c.Cookie(accessTokenCookie)
	}
	if user, err := h.service.Parse(token); err == nil {
		h.service.RevokeSession(c, user.ID, user.SessionID)
	}
	c.SetSameSite(http.SameSiteStrictMode)
	c.SetCookie(accessTokenCookie, "", -1, "/", "", requestIsHTTPS(c), true)
	c.JSON(http.StatusOK, gin.H{"code": "OK"})
}

func (h *Handler) sessions(c *gin.Context) {
	items, err := h.service.Sessions(c, CurrentUser(c))
	if err != nil {
		c.JSON(500, gin.H{"code": "INTERNAL_ERROR"})
		return
	}
	c.JSON(200, gin.H{"code": "OK", "data": items})
}
func (h *Handler) revokeOtherSessions(c *gin.Context) {
	user := CurrentUser(c)
	if h.service.RevokeOtherSessions(c, user) != nil {
		c.JSON(500, gin.H{"code": "INTERNAL_ERROR"})
		return
	}
	_ = h.service.WriteAudit(c, &user.ID, "auth.sessions_revoked", "user", user.ID.String())
	c.JSON(200, gin.H{"code": "OK"})
}

func requestIsHTTPS(c *gin.Context) bool {
	return c.Request.TLS != nil || strings.EqualFold(c.GetHeader("X-Forwarded-Proto"), "https")
}

func (h *Handler) RequireRoles(roles ...string) gin.HandlerFunc {
	allowed := make(map[string]struct{}, len(roles))
	for _, role := range roles {
		allowed[role] = struct{}{}
	}
	return func(c *gin.Context) {
		user := c.MustGet("auth_user").(User)
		if _, ok := allowed[user.RoleCode]; !ok {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"code": "FORBIDDEN"})
			return
		}
		c.Next()
	}
}

func (h *Handler) auditLogs(c *gin.Context) {
	items, err := h.service.AuditLogs(c, 50)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": "INTERNAL_ERROR"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"code": "OK", "data": items})
}

func (h *Handler) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.GetHeader("Authorization")
		token := strings.TrimPrefix(header, "Bearer ")
		if !strings.HasPrefix(header, "Bearer ") {
			token, _ = c.Cookie(accessTokenCookie)
		}
		if token == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"code": "UNAUTHORIZED"})
			return
		}
		user, err := h.service.Parse(token)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"code": "UNAUTHORIZED"})
			return
		}
		c.Set("auth_user", user)
		c.Next()
	}
}

func (h *Handler) me(c *gin.Context) {
	user, _ := c.Get("auth_user")
	c.JSON(http.StatusOK, gin.H{"code": "OK", "data": user})
}
func (h *Handler) menus(c *gin.Context) {
	user := c.MustGet("auth_user").(User)
	menus, err := h.service.Menus(c, user.RoleCode)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": "INTERNAL_ERROR"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"code": "OK", "data": menus})
}
