package auth

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

type Handler struct{ service *Service }

func CurrentUser(c *gin.Context) User { return c.MustGet("auth_user").(User) }

func NewHandler(service *Service) *Handler { return &Handler{service: service} }

func (h *Handler) Register(r *gin.RouterGroup) {
	r.POST("/auth/login", h.login)
	authed := r.Group("")
	authed.Use(h.Middleware())
	authed.GET("/auth/me", h.me)
	authed.GET("/auth/menus", h.menus)
	authed.GET("/audit-logs", h.RequireRoles("admin"), h.auditLogs)
}

func (h *Handler) login(c *gin.Context) {
	var input struct {
		Username string `json:"username" binding:"required,max=64"`
		Password string `json:"password" binding:"required,min=8,max=128"`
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
	c.JSON(http.StatusOK, gin.H{"code": "OK", "data": gin.H{"access_token": token, "token_type": "Bearer", "user": user}})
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
		if !strings.HasPrefix(header, "Bearer ") {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"code": "UNAUTHORIZED"})
			return
		}
		user, err := h.service.Parse(strings.TrimPrefix(header, "Bearer "))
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
