package business

import (
	"flowx/backend/internal/controlapi/auth"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"net/http"
	"time"
)

func (h *Handler) registerUserRoutes(r *gin.RouterGroup) {
	r.GET("/roles", h.listRoles)
	r.GET("/users", h.listUsers)
	r.POST("/users", h.createUser)
	r.PATCH("/users/:id", h.updateUser)
	r.DELETE("/users/:id", h.deleteUser)
	r.POST("/users/:id/status", h.userStatus)
	r.POST("/channels/:id/login-user", h.bindChannelUser)
}
func adminOnly(c *gin.Context) bool {
	if auth.CurrentUser(c).RoleCode != "admin" {
		c.JSON(http.StatusForbidden, gin.H{"code": "FORBIDDEN"})
		return false
	}
	return true
}
func (h *Handler) listRoles(c *gin.Context) {
	if !adminOnly(c) {
		return
	}
	rows, err := h.db.Query(c, `SELECT id,code,name,created_at FROM fx_roles ORDER BY code`)
	if dbError(c, err) {
		return
	}
	defer rows.Close()
	out := []gin.H{}
	for rows.Next() {
		var id uuid.UUID
		var code, name string
		var at time.Time
		if rows.Scan(&id, &code, &name, &at) == nil {
			out = append(out, gin.H{"id": id, "code": code, "name": name, "created_at": at})
		}
	}
	ok(c, out)
}
func (h *Handler) listUsers(c *gin.Context) {
	if !adminOnly(c) {
		return
	}
	keyword, role, status := c.Query("keyword"), c.Query("role_code"), c.Query("status")
	var total int64
	if dbError(c, h.db.QueryRow(c, `SELECT count(*) FROM fx_users u JOIN fx_roles r ON r.id=u.role_id WHERE($1='' OR u.username ILIKE '%'||$1||'%' OR u.display_name ILIKE '%'||$1||'%')AND($2='' OR r.code=$2)AND($3='' OR u.status=$3)`, keyword, role, status).Scan(&total)) {
		return
	}
	rows, err := h.db.Query(c, `SELECT u.id,u.username,u.display_name,r.code,u.status,u.created_at,u.updated_at FROM fx_users u JOIN fx_roles r ON r.id=u.role_id WHERE($1='' OR u.username ILIKE '%'||$1||'%' OR u.display_name ILIKE '%'||$1||'%')AND($2='' OR r.code=$2)AND($3='' OR u.status=$3) ORDER BY u.created_at DESC LIMIT $4 OFFSET $5`, keyword, role, status, pageLimit(c), pageOffset(c))
	if dbError(c, err) {
		return
	}
	defer rows.Close()
	out := []gin.H{}
	for rows.Next() {
		var id uuid.UUID
		var username, name, role, status string
		var created, updated time.Time
		if rows.Scan(&id, &username, &name, &role, &status, &created, &updated) == nil {
			out = append(out, gin.H{"id": id, "username": username, "display_name": name, "role_code": role, "status": status, "created_at": created, "updated_at": updated})
		}
	}
	pagedOK(c, out, total)
}
func (h *Handler) createUser(c *gin.Context) {
	if !adminOnly(c) {
		return
	}
	var in struct {
		Username    string `json:"username" binding:"required,alphanum,min=3,max=64"`
		DisplayName string `json:"display_name" binding:"required,max=100"`
		Password    string `json:"password" binding:"required,min=12,max=128"`
		RoleCode    string `json:"role_code" binding:"required,oneof=admin operator finance channel"`
	}
	if !bind(c, &in) {
		return
	}
	salt, hash, err := auth.HashPassword(in.Password)
	if err != nil {
		c.JSON(400, gin.H{"code": "WEAK_PASSWORD"})
		return
	}
	var id uuid.UUID
	err = h.db.QueryRow(c, `INSERT INTO fx_users(username,display_name,password_salt,password_hash,role_id)SELECT $1,$2,$3,$4,id FROM fx_roles WHERE code=$5 RETURNING id`, in.Username, in.DisplayName, salt, hash, in.RoleCode).Scan(&id)
	if dbError(c, err) {
		return
	}
	h.log(c, "user.create", "user", id)
	created(c, gin.H{"id": id})
}
func (h *Handler) userStatus(c *gin.Context) {
	if !adminOnly(c) {
		return
	}
	id, yes := pathID(c)
	if !yes {
		return
	}
	var in struct {
		Status string `json:"status" binding:"required,oneof=enabled disabled locked"`
	}
	if !bind(c, &in) {
		return
	}
	if id == auth.CurrentUser(c).ID && in.Status != "enabled" {
		c.JSON(409, gin.H{"code": "CANNOT_DISABLE_SELF"})
		return
	}
	tag, err := h.db.Exec(c, `UPDATE fx_users SET status=$2,updated_at=now()WHERE id=$1`, id, in.Status)
	if dbExec(c, tag, err) {
		return
	}
	h.log(c, "user.status", "user", id)
	ok(c, gin.H{"id": id, "status": in.Status})
}

func (h *Handler) updateUser(c *gin.Context) {
	if !adminOnly(c) {
		return
	}
	id, yes := pathID(c)
	if !yes {
		return
	}
	var in struct {
		Username    string `json:"username" binding:"required,alphanum,min=3,max=64"`
		DisplayName string `json:"display_name" binding:"required,max=100"`
		Password    string `json:"password" binding:"omitempty,min=12,max=128"`
		RoleCode    string `json:"role_code" binding:"required,oneof=admin operator finance channel"`
	}
	if !bind(c, &in) {
		return
	}
	if id == auth.CurrentUser(c).ID && in.RoleCode != "admin" {
		c.JSON(http.StatusConflict, gin.H{"code": "CANNOT_CHANGE_SELF_ROLE"})
		return
	}
	tx, err := h.db.Begin(c)
	if dbError(c, err) {
		return
	}
	defer tx.Rollback(c) //nolint:errcheck
	if in.Password == "" {
		_, err = tx.Exec(c, `UPDATE fx_users SET username=$2,display_name=$3,role_id=(SELECT id FROM fx_roles WHERE code=$4),updated_at=now()WHERE id=$1`, id, in.Username, in.DisplayName, in.RoleCode)
	} else {
		var salt, hash []byte
		salt, hash, err = auth.HashPassword(in.Password)
		if err == nil {
			_, err = tx.Exec(c, `UPDATE fx_users SET username=$2,display_name=$3,role_id=(SELECT id FROM fx_roles WHERE code=$4),password_salt=$5,password_hash=$6,updated_at=now()WHERE id=$1`, id, in.Username, in.DisplayName, in.RoleCode, salt, hash)
		}
	}
	if dbError(c, err) {
		return
	}
	if err = tx.Commit(c); dbError(c, err) {
		return
	}
	h.log(c, "user.update", "user", id)
	ok(c, gin.H{"id": id})
}

func (h *Handler) deleteUser(c *gin.Context) {
	if !adminOnly(c) {
		return
	}
	id, yes := pathID(c)
	if !yes {
		return
	}
	if id == auth.CurrentUser(c).ID {
		c.JSON(http.StatusConflict, gin.H{"code": "CANNOT_DELETE_SELF"})
		return
	}
	tag, err := h.db.Exec(c, `DELETE FROM fx_users WHERE id=$1`, id)
	if err != nil {
		c.JSON(http.StatusConflict, gin.H{"code": "USER_IN_USE"})
		return
	}
	if tag.RowsAffected() == 0 {
		c.JSON(http.StatusNotFound, gin.H{"code": "NOT_FOUND"})
		return
	}
	h.log(c, "user.delete", "user", id)
	ok(c, gin.H{"id": id})
}
func (h *Handler) bindChannelUser(c *gin.Context) {
	if !adminOnly(c) {
		return
	}
	channel, yes := pathID(c)
	if !yes {
		return
	}
	var in struct {
		UserID uuid.UUID `json:"user_id" binding:"required"`
	}
	if !bind(c, &in) {
		return
	}
	tag, err := h.db.Exec(c, `UPDATE fx_channels SET login_user_id=$2,updated_at=now()WHERE id=$1 AND EXISTS(SELECT 1 FROM fx_users u JOIN fx_roles r ON r.id=u.role_id WHERE u.id=$2 AND r.code='channel')`, channel, in.UserID)
	if dbExec(c, tag, err) {
		return
	}
	h.log(c, "channel.bind_user", "channel", channel)
	ok(c, gin.H{"id": channel, "user_id": in.UserID})
}
