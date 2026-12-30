package business

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"flowx/backend/internal/controlapi/auth"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type linkInput struct {
	ChannelID        uuid.UUID  `json:"channel_id" binding:"required"`
	LinkType         string     `json:"link_type" binding:"omitempty,oneof=tracking smart"`
	OfferID          *uuid.UUID `json:"offer_id"`
	RuleSetID        *uuid.UUID `json:"rule_set_id"`
	DomainEndpointID uuid.UUID  `json:"domain_endpoint_id" binding:"required"`
	ShortCode        string     `json:"short_code" binding:"omitempty,min=4,max=24"`
	AllowedParams    []string   `json:"allowed_params"`
	ExpiresAt        *time.Time `json:"expires_at"`
	FallbackURL      string     `json:"fallback_url" binding:"omitempty,max=2000"`
}
type linkRow struct {
	ID               uuid.UUID  `json:"id"`
	ShortCode        string     `json:"short_code"`
	ChannelID        uuid.UUID  `json:"channel_id"`
	OfferID          *uuid.UUID `json:"offer_id"`
	RuleSetID        *uuid.UUID `json:"rule_set_id"`
	LinkType         string     `json:"link_type"`
	ChannelName      string     `json:"channel_name"`
	OfferName        string     `json:"offer_name"`
	RuleSetName      string     `json:"rule_set_name"`
	DomainEndpointID uuid.UUID  `json:"domain_endpoint_id"`
	Status           string     `json:"status"`
	AllowedParams    []string   `json:"allowed_params"`
	ConfigVersion    int        `json:"config_version"`
	URL              string     `json:"url"`
	FallbackURL      string     `json:"fallback_url"`
	ExpiresAt        *time.Time `json:"expires_at"`
	CreatedAt        time.Time  `json:"created_at"`
}
type batchLinkInput struct {
	linkInput
	Count          int    `json:"count"`
	IdempotencyKey string `json:"idempotency_key"`
}

func (h *Handler) registerLinkRoutes(r *gin.RouterGroup) {
	r.POST("/links", h.createLink)
	r.PATCH("/links/:id", h.updateLink)
	r.POST("/links/:id/status", h.linkStatus)
	r.POST("/links/batch", h.batchLinks)
	r.POST("/links/batch-update", h.batchUpdateLinks)
	r.GET("/jobs", h.listJobs)
	r.POST("/jobs/:id/cancel", h.cancelJob)
	r.GET("/jobs/:id/download", h.downloadJob)
}
func (h *Handler) updateLink(c *gin.Context) {
	id, yes := pathID(c)
	if !yes {
		return
	}
	var in struct {
		AllowedParams []string   `json:"allowed_params"`
		ExpiresAt     *time.Time `json:"expires_at"`
		FallbackURL   string     `json:"fallback_url" binding:"omitempty,max=2000"`
	}
	if !bind(c, &in) {
		return
	}
	if in.FallbackURL != "" && !validateTarget(in.FallbackURL) {
		c.JSON(400, gin.H{"code": "INVALID_FALLBACK_URL"})
		return
	}
	in.AllowedParams = normalizeParams(in.AllowedParams)
	tag, err := h.db.Exec(c, `UPDATE fx_tracking_links SET allowed_params=$2,expires_at=$3,fallback_url=$4,config_version=config_version+1,updated_at=now() WHERE id=$1`, id, in.AllowedParams, in.ExpiresAt, in.FallbackURL)
	if dbExec(c, tag, err) {
		return
	}
	h.log(c, "link.update", "tracking_link", id)
	ok(c, gin.H{"id": id})
}
func (h *Handler) RegisterRead(r *gin.RouterGroup) {
	r.GET("/promo-links", h.listPromoLinks)
	r.GET("/channels", h.listChannels)
	r.GET("/customers", h.listCustomers)
	r.GET("/dashboard/alerts", h.dashboardAlerts)
	r.GET("/system/status", h.systemStatus)
}
func (h *Handler) downloadJob(c *gin.Context) {
	id, yes := pathID(c)
	if !yes {
		return
	}
	u := auth.CurrentUser(c)
	var path, status string
	if h.db.QueryRow(c, `SELECT COALESCE(result_object_key,''),status FROM fx_jobs WHERE id=$1 AND($2='admin' OR created_by=$3)`, id, u.RoleCode, u.ID).Scan(&path, &status) != nil {
		c.JSON(404, gin.H{"code": "NOT_FOUND"})
		return
	}
	if status != "succeeded" || path == "" {
		c.JSON(409, gin.H{"code": "JOB_RESULT_NOT_READY"})
		return
	}
	c.Header("Content-Disposition", `attachment; filename="flowx-links-`+id.String()+`.csv"`)
	c.File(path)
}
func (h *Handler) listJobs(c *gin.Context) {
	u := auth.CurrentUser(c)
	status := c.Query("status")
	var total int64
	if dbError(c, h.db.QueryRow(c, `SELECT count(*) FROM fx_jobs WHERE($1='admin' OR created_by=$2)AND($3='' OR status=$3)`, u.RoleCode, u.ID, status).Scan(&total)) {
		return
	}
	rows, err := h.db.Query(c, `SELECT id,job_type,status,total_count,success_count,failed_count,COALESCE(error_summary,'{}'),created_at,updated_at FROM fx_jobs WHERE($1='admin' OR created_by=$2)AND($3='' OR status=$3)ORDER BY created_at DESC,id DESC LIMIT $4 OFFSET $5`, u.RoleCode, u.ID, status, pageLimit(c), pageOffset(c))
	if dbError(c, err) {
		return
	}
	defer rows.Close()
	out := []gin.H{}
	for rows.Next() {
		var id uuid.UUID
		var typ, status string
		var total, success, failed int
		var summary []byte
		var created, updated time.Time
		if rows.Scan(&id, &typ, &status, &total, &success, &failed, &summary, &created, &updated) == nil {
			out = append(out, gin.H{"id": id, "job_type": typ, "status": status, "total_count": total, "success_count": success, "failed_count": failed, "error_summary": string(summary), "created_at": created, "updated_at": updated})
		}
	}
	pagedOK(c, out, total)
}
func (h *Handler) cancelJob(c *gin.Context) {
	id, yes := pathID(c)
	if !yes {
		return
	}
	u := auth.CurrentUser(c)
	tag, err := h.db.Exec(c, `UPDATE fx_jobs SET status='cancelled',updated_at=now()WHERE id=$1 AND status='queued' AND($2='admin' OR created_by=$3)`, id, u.RoleCode, u.ID)
	if dbExec(c, tag, err) {
		return
	}
	h.log(c, "job.cancel", "job", id)
	ok(c, gin.H{"id": id, "status": "cancelled"})
}
func shortCode() string {
	b := make([]byte, 9)
	_, _ = rand.Read(b)
	return strings.TrimRight(base64.RawURLEncoding.EncodeToString(b), "=")
}
func normalizeParams(in []string) []string {
	allow := map[string]bool{"sub1": true, "sub2": true, "sub3": true, "sub4": true, "sub5": true, "utm_source": true, "utm_medium": true, "utm_campaign": true, "creative_id": true}
	out := []string{}
	seen := map[string]bool{}
	for _, p := range in {
		p = strings.ToLower(strings.TrimSpace(p))
		if allow[p] && !seen[p] {
			out = append(out, p)
			seen[p] = true
		}
	}
	return out
}
func (h *Handler) createLink(c *gin.Context) {
	var in linkInput
	if !bind(c, &in) {
		return
	}
	if in.ShortCode == "" {
		in.ShortCode = shortCode()
	}
	if in.LinkType == "" {
		in.LinkType = "tracking"
	}
	if (in.LinkType == "tracking" && in.OfferID == nil) || (in.LinkType == "smart" && in.RuleSetID == nil) {
		c.JSON(http.StatusBadRequest, gin.H{"code": "INVALID_LINK_TARGET"})
		return
	}
	if in.FallbackURL != "" {
		if !validateTarget(in.FallbackURL) {
			c.JSON(400, gin.H{"code": "INVALID_FALLBACK_URL"})
			return
		}
	}
	in.AllowedParams = normalizeParams(in.AllowedParams)
	var v linkRow
	err := h.db.QueryRow(c, `INSERT INTO fx_tracking_links(short_code,channel_id,link_type,offer_id,rule_set_id,domain_endpoint_id,allowed_params,expires_at,fallback_url,published_at)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,now())RETURNING id,short_code,channel_id,offer_id,domain_endpoint_id,status,allowed_params,config_version,expires_at,created_at`, in.ShortCode, in.ChannelID, in.LinkType, in.OfferID, in.RuleSetID, in.DomainEndpointID, in.AllowedParams, in.ExpiresAt, in.FallbackURL).Scan(&v.ID, &v.ShortCode, &v.ChannelID, &v.OfferID, &v.DomainEndpointID, &v.Status, &v.AllowedParams, &v.ConfigVersion, &v.ExpiresAt, &v.CreatedAt)
	if dbError(c, err) {
		return
	}
	h.log(c, "link.create", "tracking_link", v.ID)
	created(c, v)
}

type batchUpdateInput struct {
	IDs            []uuid.UUID `json:"ids" binding:"required,min=1,max=100000"`
	Status         string      `json:"status" binding:"omitempty,oneof=active disabled expired"`
	RuleSetID      *uuid.UUID  `json:"rule_set_id"`
	IdempotencyKey string      `json:"idempotency_key" binding:"required,max=128"`
}

func (h *Handler) batchUpdateLinks(c *gin.Context) {
	var in batchUpdateInput
	if !bind(c, &in) {
		return
	}
	if in.Status == "" && in.RuleSetID == nil {
		c.JSON(400, gin.H{"code": "NO_CHANGES"})
		return
	}
	raw, _ := json.Marshal(in)
	sum := sha256.Sum256(raw)
	expected := fmt.Sprintf("%x", sum[:])
	u := auth.CurrentUser(c)
	var id uuid.UUID
	var status, storedHash string
	err := h.db.QueryRow(c, `INSERT INTO fx_jobs(job_type,idempotency_key,request_hash,status,total_count,request_payload,created_by)VALUES('link_batch_update',$1,$2,'queued',$3,$4,$5)ON CONFLICT(created_by,job_type,idempotency_key)DO UPDATE SET updated_at=fx_jobs.updated_at RETURNING id,status,request_hash`, in.IdempotencyKey, expected, len(in.IDs), raw, u.ID).Scan(&id, &status, &storedHash)
	if dbError(c, err) {
		return
	}
	if storedHash != expected {
		c.JSON(409, gin.H{"code": "IDEMPOTENCY_KEY_REUSED"})
		return
	}
	h.log(c, "link.batch_update", "job", id)
	c.JSON(202, gin.H{"code": "OK", "data": gin.H{"job_id": id, "status": status}})
}
func (h *Handler) listLinks(c *gin.Context) {
	scope := nullableUUID(c.Query("channel_id"))
	u := auth.CurrentUser(c)
	if u.RoleCode == "channel" {
		var id uuid.UUID
		if h.db.QueryRow(c, `SELECT id FROM fx_channels WHERE login_user_id=$1`, u.ID).Scan(&id) != nil {
			c.JSON(403, gin.H{"code": "CHANNEL_SCOPE_MISSING"})
			return
		}
		scope = id
	}
	linkType, status, keyword := c.Query("link_type"), c.Query("status"), c.Query("keyword")
	where := ` FROM fx_tracking_links l JOIN fx_domain_endpoints d ON d.id=l.domain_endpoint_id JOIN fx_channels ch ON ch.id=l.channel_id LEFT JOIN fx_offers o ON o.id=l.offer_id LEFT JOIN fx_rule_sets r ON r.id=l.rule_set_id WHERE($1::uuid IS NULL OR l.channel_id=$1)AND($2='' OR l.link_type=$2)AND($3='' OR l.status=$3)AND($4='' OR l.short_code ILIKE $4||'%')`
	var total int64
	if dbError(c, h.db.QueryRow(c, `SELECT count(*)`+where, scope, linkType, status, keyword).Scan(&total)) {
		return
	}
	rows, err := h.db.Query(c, `SELECT l.id,l.short_code,l.channel_id,l.offer_id,l.rule_set_id,l.link_type,ch.name,COALESCE(o.name,''),COALESCE(r.name,''),l.domain_endpoint_id,l.status,l.allowed_params,l.config_version,l.expires_at,l.created_at,COALESCE(l.fallback_url,''),(CASE WHEN d.tls_enabled THEN 'https://' ELSE 'http://' END)||d.hostname||CASE WHEN(d.tls_enabled AND d.port=443)OR(NOT d.tls_enabled AND d.port=80)THEN '' ELSE ':'||d.port::text END||'/r/'||l.short_code`+where+` ORDER BY l.created_at DESC,l.id DESC LIMIT $5 OFFSET $6`, scope, linkType, status, keyword, pageLimit(c), pageOffset(c))
	if dbError(c, err) {
		return
	}
	defer rows.Close()
	items := []linkRow{}
	for rows.Next() {
		var v linkRow
		if rows.Scan(&v.ID, &v.ShortCode, &v.ChannelID, &v.OfferID, &v.RuleSetID, &v.LinkType, &v.ChannelName, &v.OfferName, &v.RuleSetName, &v.DomainEndpointID, &v.Status, &v.AllowedParams, &v.ConfigVersion, &v.ExpiresAt, &v.CreatedAt, &v.FallbackURL, &v.URL) == nil {
			items = append(items, v)
		}
	}
	pagedOK(c, items, total)
}
func (h *Handler) linkStatus(c *gin.Context) {
	id, yes := pathID(c)
	if !yes {
		return
	}
	var in struct {
		Status string `json:"status" binding:"required,oneof=active disabled expired"`
	}
	if !bind(c, &in) {
		return
	}
	tag, err := h.db.Exec(c, `UPDATE fx_tracking_links SET status=$2,config_version=config_version+1,updated_at=now() WHERE id=$1`, id, in.Status)
	if dbExec(c, tag, err) {
		return
	}
	h.log(c, "link.status", "tracking_link", id)
	ok(c, gin.H{"id": id, "status": in.Status})
}
func (h *Handler) batchLinks(c *gin.Context) {
	var in batchLinkInput
	if !bind(c, &in) {
		return
	}
	if in.Count < 1 || in.Count > 100000 || len(in.IdempotencyKey) == 0 || len(in.IdempotencyKey) > 128 || in.OfferID == nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": "INVALID_ARGUMENT"})
		return
	}
	if in.FallbackURL != "" {
		if !validateTarget(in.FallbackURL) {
			c.JSON(400, gin.H{"code": "INVALID_FALLBACK_URL"})
			return
		}
	}
	user := auth.CurrentUser(c)
	var jobID uuid.UUID
	raw, _ := json.Marshal(in)
	sum := sha256.Sum256(raw)
	var status, storedHash string
	err := h.db.QueryRow(c, `INSERT INTO fx_jobs(job_type,idempotency_key,request_hash,status,total_count,request_payload,created_by)VALUES('link_batch_create',$1,$2,'queued',$3,$4,$5)ON CONFLICT(created_by,job_type,idempotency_key)DO UPDATE SET updated_at=fx_jobs.updated_at RETURNING id,status,request_hash`, in.IdempotencyKey, fmt.Sprintf("%x", sum[:]), in.Count, raw, user.ID).Scan(&jobID, &status, &storedHash)
	if dbError(c, err) {
		return
	}
	if storedHash != fmt.Sprintf("%x", sum[:]) {
		c.JSON(http.StatusConflict, gin.H{"code": "IDEMPOTENCY_KEY_REUSED"})
		return
	}
	h.log(c, "link.batch_create", "job", jobID)
	c.JSON(http.StatusAccepted, gin.H{"code": "OK", "data": gin.H{"job_id": jobID, "count": in.Count, "status": status}})
}

func deterministicCode(job uuid.UUID, index int) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s:%d", job, index)))
	return base64.RawURLEncoding.EncodeToString(sum[:9])
}
func (h *Handler) jobLoop(ctx context.Context) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			h.processLinkJob(ctx)
		}
	}
}
func (h *Handler) processLinkJob(ctx context.Context) {
	var id uuid.UUID
	var raw []byte
	var jobType string
	if h.db.QueryRow(ctx, `UPDATE fx_jobs SET status='running',updated_at=now()WHERE id=(SELECT id FROM fx_jobs WHERE job_type IN('link_batch_create','link_batch_update') AND status='queued' ORDER BY created_at FOR UPDATE SKIP LOCKED LIMIT 1)RETURNING id,job_type,request_payload`).Scan(&id, &jobType, &raw) != nil {
		return
	}
	if jobType == "link_batch_update" {
		h.processLinkUpdate(ctx, id, raw)
		return
	}
	var in batchLinkInput
	if json.Unmarshal(raw, &in) != nil {
		_, _ = h.db.Exec(ctx, `UPDATE fx_jobs SET status='failed',error_summary='{"reason":"invalid payload"}',updated_at=now()WHERE id=$1`, id)
		return
	}
	params := normalizeParams(in.AllowedParams)
	success := 0
	for start := 0; start < in.Count; start += 1000 {
		end := min(start+1000, in.Count)
		tx, err := h.db.Begin(ctx)
		if err != nil {
			break
		}
		batch := &pgx.Batch{}
		for i := start; i < end; i++ {
			batch.Queue(`INSERT INTO fx_tracking_links(short_code,channel_id,link_type,offer_id,domain_endpoint_id,allowed_params,expires_at,fallback_url,published_at)VALUES($1,$2,'tracking',$3,$4,$5,$6,$7,now())ON CONFLICT(domain_endpoint_id,short_code)DO NOTHING`, deterministicCode(id, i), in.ChannelID, in.OfferID, in.DomainEndpointID, params, in.ExpiresAt, in.FallbackURL)
		}
		br := tx.SendBatch(ctx, batch)
		chunkOK := true
		for i := start; i < end; i++ {
			_, e := br.Exec()
			if e != nil {
				chunkOK = false
				break
			}
			success++
		}
		_ = br.Close()
		if !chunkOK || tx.Commit(ctx) != nil {
			_ = tx.Rollback(ctx)
			break
		}
		_, _ = h.db.Exec(ctx, `UPDATE fx_jobs SET success_count=$2,updated_at=now()WHERE id=$1`, id, success)
	}
	status := "succeeded"
	if success < in.Count {
		status = "partially_succeeded"
	}
	_, _ = h.db.Exec(ctx, `UPDATE fx_jobs SET status=$2,success_count=$3,failed_count=total_count-$3,updated_at=now()WHERE id=$1`, id, status, success)
	if status == "succeeded" {
		h.writeLinkResult(ctx, id, in)
	}
}
func (h *Handler) processLinkUpdate(ctx context.Context, id uuid.UUID, raw []byte) {
	var in batchUpdateInput
	if json.Unmarshal(raw, &in) != nil {
		_, _ = h.db.Exec(ctx, `UPDATE fx_jobs SET status='failed',error_summary='{"reason":"invalid payload"}',updated_at=now()WHERE id=$1`, id)
		return
	}
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return
	}
	defer tx.Rollback(ctx)
	success := 0
	for _, linkID := range in.IDs {
		tag, e := tx.Exec(ctx, `UPDATE fx_tracking_links SET status=COALESCE(NULLIF($2,''),status),rule_set_id=COALESCE($3,rule_set_id),offer_id=CASE WHEN $3::uuid IS NULL THEN offer_id ELSE NULL END,link_type=CASE WHEN $3::uuid IS NULL THEN link_type ELSE 'smart' END,config_version=config_version+1,updated_at=now()WHERE id=$1`, linkID, in.Status, in.RuleSetID)
		if e != nil {
			err = e
			break
		}
		success += int(tag.RowsAffected())
	}
	if err == nil {
		err = tx.Commit(ctx)
	}
	status := "succeeded"
	if err != nil || success < len(in.IDs) {
		status = "partially_succeeded"
	}
	_, _ = h.db.Exec(ctx, `UPDATE fx_jobs SET status=$2,success_count=$3,failed_count=total_count-$3,error_summary=CASE WHEN $4='' THEN NULL ELSE jsonb_build_object('reason',$4)END,updated_at=now()WHERE id=$1`, id, status, success, fmt.Sprint(err))
}
func (h *Handler) writeLinkResult(ctx context.Context, id uuid.UUID, in batchLinkInput) {
	dir := businessEnv("FLOWX_EXPORT_DIR", "/data/exports")
	if os.MkdirAll(dir, 0700) != nil {
		return
	}
	path := filepath.Join(dir, id.String()+"-links.csv")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return
	}
	w := csv.NewWriter(f)
	_ = w.Write([]string{"short_code"})
	for i := 0; i < in.Count; i++ {
		_ = w.Write([]string{deterministicCode(id, i)})
	}
	w.Flush()
	err = w.Error()
	if e := f.Close(); err == nil {
		err = e
	}
	if err == nil {
		_, _ = h.db.Exec(ctx, `UPDATE fx_jobs SET result_object_key=$2,expires_at=now()+interval '24 hours'WHERE id=$1`, id, path)
	} else {
		_ = os.Remove(path)
	}
}
