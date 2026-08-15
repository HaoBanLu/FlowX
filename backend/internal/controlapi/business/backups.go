package business

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"flowx/backend/internal/controlapi/auth"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func (h *Handler) registerBackupRoutes(r *gin.RouterGroup) {
	r.POST("/backups", h.createBackup)
	r.GET("/backups", h.listBackups)
	r.GET("/backups/:id/download", h.downloadBackup)
	r.POST("/backups/upload", h.uploadBackup)
	r.POST("/restores", h.createRestore)
	r.POST("/restores/:id/approve", h.approveRestore)
	r.GET("/restores", h.listRestores)
}
func backupDir() string {
	v := os.Getenv("FLOWX_BACKUP_DIR")
	if v == "" {
		return "/backups"
	}
	return v
}
func (h *Handler) createBackup(c *gin.Context) {
	if !adminOnly(c) {
		return
	}
	var in struct {
		SourceType string `json:"source_type" binding:"required,oneof=postgres"`
	}
	if !bind(c, &in) {
		return
	}
	id := uuid.New()
	key := id.String() + ".dump"
	_, err := h.db.Exec(c, `INSERT INTO fx_backup_sets(id,environment,source_type,backup_type,engine_version,object_key,status)VALUES($1,$2,$3,'full','postgres-18',$4,'queued')`, id, envName(), in.SourceType, key)
	if dbError(c, err) {
		return
	}
	h.log(c, "backup.create", "backup_set", id)
	c.JSON(http.StatusAccepted, gin.H{"code": "OK", "data": gin.H{"id": id, "status": "queued"}})
}
func (h *Handler) listBackups(c *gin.Context) {
	if !adminOnly(c) {
		return
	}
	rows, err := h.db.Query(c, `SELECT id,environment,source_type,backup_type,object_key,size_bytes,sha256,status,verified_at,pinned_at,created_at,completed_at FROM fx_backup_sets ORDER BY created_at DESC LIMIT 100`)
	if dbError(c, err) {
		return
	}
	defer rows.Close()
	out := []gin.H{}
	for rows.Next() {
		var id uuid.UUID
		var environment, source, typ, key, status string
		var size int64
		var hash *string
		var verified, pinned, completed *time.Time
		var created time.Time
		if rows.Scan(&id, &environment, &source, &typ, &key, &size, &hash, &status, &verified, &pinned, &created, &completed) == nil {
			out = append(out, gin.H{"id": id, "environment": environment, "source_type": source, "backup_type": typ, "object_key": key, "size_bytes": size, "sha256": hash, "status": status, "verified_at": verified, "pinned_at": pinned, "created_at": created, "completed_at": completed})
		}
	}
	ok(c, out)
}
func (h *Handler) downloadBackup(c *gin.Context) {
	if !adminOnly(c) {
		return
	}
	id, yes := pathID(c)
	if !yes {
		return
	}
	var key, status string
	if h.db.QueryRow(c, `SELECT object_key,status FROM fx_backup_sets WHERE id=$1`, id).Scan(&key, &status) != nil || status != "completed" {
		c.JSON(404, gin.H{"code": "NOT_FOUND"})
		return
	}
	path := filepath.Join(backupDir(), filepath.Base(key))
	if _, err := os.Stat(path); err != nil {
		c.JSON(404, gin.H{"code": "FILE_NOT_FOUND"})
		return
	}
	h.log(c, "backup.download", "backup_set", id)
	c.FileAttachment(path, filepath.Base(path))
}
func (h *Handler) uploadBackup(c *gin.Context) {
	if !adminOnly(c) {
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 5<<30)
	file, header, err := c.Request.FormFile("file")
	if err != nil || !strings.HasSuffix(strings.ToLower(header.Filename), ".dump") {
		c.JSON(400, gin.H{"code": "INVALID_BACKUP_FILE"})
		return
	}
	defer file.Close()
	id := uuid.New()
	key := id.String() + ".dump"
	if err = os.MkdirAll(backupDir(), 0700); err != nil {
		c.JSON(500, gin.H{"code": "STORAGE_ERROR"})
		return
	}
	out, err := os.OpenFile(filepath.Join(backupDir(), key), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		c.JSON(500, gin.H{"code": "STORAGE_ERROR"})
		return
	}
	hash := sha256.New()
	size, copyErr := io.Copy(io.MultiWriter(out, hash), file)
	closeErr := out.Close()
	if copyErr != nil || closeErr != nil {
		_ = os.Remove(filepath.Join(backupDir(), key))
		c.JSON(500, gin.H{"code": "STORAGE_ERROR"})
		return
	}
	digest := hex.EncodeToString(hash.Sum(nil))
	_, err = h.db.Exec(c, `INSERT INTO fx_backup_sets(id,environment,source_type,backup_type,engine_version,object_key,size_bytes,sha256,status)VALUES($1,$2,'postgres','uploaded','postgres-18',$3,$4,$5,'verifying')`, id, envName(), key, size, digest)
	if dbError(c, err) {
		return
	}
	h.log(c, "backup.upload", "backup_set", id)
	created(c, gin.H{"id": id, "size_bytes": size, "sha256": digest, "status": "verifying"})
}
func (h *Handler) createRestore(c *gin.Context) {
	if !adminOnly(c) {
		return
	}
	var in struct {
		BackupSetID uuid.UUID `json:"backup_set_id" binding:"required"`
	}
	if !bind(c, &in) {
		return
	}
	u := auth.CurrentUser(c)
	var id uuid.UUID
	err := h.db.QueryRow(c, `INSERT INTO fx_restore_jobs(backup_set_id,target_environment,status,requested_by)SELECT $1,$2,'pending_approval',$3 WHERE EXISTS(SELECT 1 FROM fx_backup_sets WHERE id=$1 AND status='completed')RETURNING id`, in.BackupSetID, envName(), u.ID).Scan(&id)
	if dbError(c, err) {
		return
	}
	h.log(c, "restore.request", "restore_job", id)
	created(c, gin.H{"id": id, "status": "pending_approval"})
}
func (h *Handler) approveRestore(c *gin.Context) {
	if !adminOnly(c) {
		return
	}
	id, yes := pathID(c)
	if !yes {
		return
	}
	u := auth.CurrentUser(c)
	tag, err := h.db.Exec(c, `UPDATE fx_restore_jobs SET status='approved',approved_by=$2,approved_at=now()WHERE id=$1 AND status='pending_approval' AND requested_by<>$2`, id, u.ID)
	if dbExec(c, tag, err) {
		return
	}
	h.log(c, "restore.approve", "restore_job", id)
	ok(c, gin.H{"id": id, "status": "approved"})
}
func (h *Handler) listRestores(c *gin.Context) {
	if !adminOnly(c) {
		return
	}
	rows, err := h.db.Query(c, `SELECT id,backup_set_id,target_environment,status,requested_by,approved_by,requested_at,completed_at,validation_summary FROM fx_restore_jobs ORDER BY requested_at DESC LIMIT 100`)
	if dbError(c, err) {
		return
	}
	defer rows.Close()
	out := []gin.H{}
	for rows.Next() {
		var id, bid, requested uuid.UUID
		var approved *uuid.UUID
		var target, status string
		var at time.Time
		var completed *time.Time
		var validation []byte
		if rows.Scan(&id, &bid, &target, &status, &requested, &approved, &at, &completed, &validation) == nil {
			out = append(out, gin.H{"id": id, "backup_set_id": bid, "target_environment": target, "status": status, "requested_by": requested, "approved_by": approved, "requested_at": at, "completed_at": completed, "validation": string(validation)})
		}
	}
	ok(c, out)
}
func envName() string {
	if v := os.Getenv("FLOWX_ENV"); v != "" {
		return v
	}
	return "development"
}
