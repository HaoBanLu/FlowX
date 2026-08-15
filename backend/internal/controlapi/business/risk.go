package business

import (
	"crypto/sha256"
	"net/http"
	"strings"
	"time"

	"flowx/backend/internal/controlapi/auth"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func (h *Handler) registerRiskRoutes(r *gin.RouterGroup) {
	r.POST("/risk-lists", h.createRisk)
	r.GET("/risk-lists", h.listRisk)
	r.DELETE("/risk-lists/:id", h.deleteRisk)
}
func (h *Handler) createRisk(c *gin.Context) {
	var in struct {
		ListType    string     `json:"list_type" binding:"required,oneof=black white"`
		SubjectType string     `json:"subject_type" binding:"required,oneof=ip subject channel offer"`
		Value       string     `json:"value" binding:"required,max=512"`
		ScopeType   string     `json:"scope_type" binding:"omitempty,oneof=global channel offer"`
		ScopeID     *uuid.UUID `json:"scope_id"`
		Reason      string     `json:"reason" binding:"max=500"`
		ExpiresAt   *time.Time `json:"expires_at"`
	}
	if !bind(c, &in) {
		return
	}
	if in.ScopeType == "" {
		in.ScopeType = "global"
	}
	sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(in.Value))))
	u := auth.CurrentUser(c)
	var id uuid.UUID
	err := h.db.QueryRow(c, `INSERT INTO fx_risk_lists(list_type,subject_type,subject_value_hash,scope_type,scope_id,reason,expires_at,created_by)VALUES($1,$2,$3,$4,$5,$6,$7,$8)RETURNING id`, in.ListType, in.SubjectType, sum[:], in.ScopeType, in.ScopeID, in.Reason, in.ExpiresAt, u.ID).Scan(&id)
	if dbError(c, err) {
		return
	}
	h.log(c, "risk_list.create", "risk_list", id)
	created(c, gin.H{"id": id, "value_hash_prefix": strings.ToUpper(strings.TrimSpace(in.Value))[:min(4, len(strings.TrimSpace(in.Value)))]})
}
func (h *Handler) listRisk(c *gin.Context) {
	rows, err := h.db.Query(c, `SELECT id,list_type,subject_type,encode(subject_value_hash,'hex'),scope_type,scope_id,COALESCE(reason,''),expires_at,created_at FROM fx_risk_lists WHERE expires_at IS NULL OR expires_at>now() ORDER BY created_at DESC LIMIT $1`, pageLimit(c))
	if dbError(c, err) {
		return
	}
	defer rows.Close()
	out := []gin.H{}
	for rows.Next() {
		var id uuid.UUID
		var lt, st, hash, scope, reason string
		var scopeID *uuid.UUID
		var exp *time.Time
		var created time.Time
		if rows.Scan(&id, &lt, &st, &hash, &scope, &scopeID, &reason, &exp, &created) == nil {
			out = append(out, gin.H{"id": id, "list_type": lt, "subject_type": st, "value_hash": hash[:12], "scope_type": scope, "scope_id": scopeID, "reason": reason, "expires_at": exp, "created_at": created})
		}
	}
	ok(c, out)
}
func (h *Handler) deleteRisk(c *gin.Context) {
	id, yes := pathID(c)
	if !yes {
		return
	}
	tag, err := h.db.Exec(c, `DELETE FROM fx_risk_lists WHERE id=$1`, id)
	if dbExec(c, tag, err) {
		return
	}
	h.log(c, "risk_list.delete", "risk_list", id)
	c.Status(http.StatusNoContent)
}
