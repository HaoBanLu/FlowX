package business

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"flowx/backend/internal/controlapi/auth"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"time"
)

func (h *Handler) registerPrivacyRoutes(r *gin.RouterGroup) {
	r.POST("/privacy/deletions", h.createDeletion)
	r.GET("/privacy/deletions", h.listDeletions)
}
func (h *Handler) createDeletion(c *gin.Context) {
	if !adminOnly(c) {
		return
	}
	var in struct {
		SubjectID string `json:"subject_id" binding:"required,len=32"`
		Reason    string `json:"reason" binding:"required,max=500"`
	}
	if !bind(c, &in) {
		return
	}
	if _, err := hex.DecodeString(in.SubjectID); err != nil {
		c.JSON(400, gin.H{"code": "INVALID_ARGUMENT", "message": "subject_id must be a 32 character hexadecimal anonymous id"})
		return
	}
	sum := sha256.Sum256([]byte(in.SubjectID))
	u := auth.CurrentUser(c)
	var id uuid.UUID
	if dbError(c, h.db.QueryRow(c, `INSERT INTO fx_data_deletion_requests(subject_hash,requested_by,reason)VALUES($1,$2,$3)RETURNING id`, sum[:], u.ID, in.Reason).Scan(&id)) {
		return
	}
	h.log(c, "privacy.deletion.create", "data_deletion", id)
	created(c, gin.H{"id": id, "status": "queued"})
}
func (h *Handler) listDeletions(c *gin.Context) {
	if !adminOnly(c) {
		return
	}
	rows, err := h.db.Query(c, `SELECT id,encode(subject_hash,'hex'),status,reason,requested_at,completed_at FROM fx_data_deletion_requests ORDER BY requested_at DESC LIMIT 100`)
	if dbError(c, err) {
		return
	}
	defer rows.Close()
	out := []gin.H{}
	for rows.Next() {
		var id uuid.UUID
		var hash, status string
		var reason *string
		var requested time.Time
		var completed *time.Time
		if rows.Scan(&id, &hash, &status, &reason, &requested, &completed) == nil {
			out = append(out, gin.H{"id": id, "subject_hash": hash[:12], "status": status, "reason": reason, "requested_at": requested, "completed_at": completed})
		}
	}
	ok(c, out)
}
func (h *Handler) deletionLoop(ctx context.Context) {
	t := time.NewTicker(30 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			h.runDeletion(ctx)
		}
	}
}
func (h *Handler) runDeletion(ctx context.Context) {
	if h.ch == nil {
		return
	}
	var id uuid.UUID
	var hash string
	err := h.db.QueryRow(ctx, `UPDATE fx_data_deletion_requests SET status='running' WHERE id=(SELECT id FROM fx_data_deletion_requests WHERE status='queued' ORDER BY requested_at FOR UPDATE SKIP LOCKED LIMIT 1)RETURNING id,encode(subject_hash,'hex')`).Scan(&id, &hash)
	if err != nil {
		return
	}
	queries := []string{`ALTER TABLE click_events DELETE WHERE lower(hex(SHA256(anonymous_subject_id)))=?`, `ALTER TABLE click_attribution_index DELETE WHERE lower(hex(SHA256(anonymous_subject_id)))=?`}
	for _, q := range queries {
		if _, err = h.ch.ExecContext(ctx, q, hash); err != nil {
			_, _ = h.db.Exec(ctx, `UPDATE fx_data_deletion_requests SET status='queued' WHERE id=$1`, id)
			return
		}
	}
	_, _ = h.db.Exec(ctx, `UPDATE fx_data_deletion_requests SET status='completed',completed_at=now()WHERE id=$1`, id)
}
