package report

import (
	"context"
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"flowx/backend/internal/controlapi/auth"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func financialMetrics(revenue, cost string, clicks uint64, conversions int64) (string, string, string, string) {
	r, _ := strconv.ParseFloat(revenue, 64)
	c, _ := strconv.ParseFloat(cost, 64)
	profit := r - c
	epc, cvr, roi := 0.0, 0.0, 0.0
	if clicks > 0 {
		epc = r / float64(clicks)
		cvr = float64(conversions) / float64(clicks)
	}
	if c > 0 {
		roi = profit / c
	}
	return fmt.Sprintf("%.6f", profit), fmt.Sprintf("%.6f", epc), fmt.Sprintf("%.6f", cvr), fmt.Sprintf("%.6f", roi)
}

func (h *Handler) registerExportRoutes(r *gin.RouterGroup) {
	r.POST("/exports", h.createExport)
	r.GET("/exports", h.listExports)
	r.GET("/exports/:id/download", h.downloadExport)
}

func (h *Handler) createExport(c *gin.Context) {
	var in struct {
		Type string    `json:"type" binding:"required,oneof=clicks conversions visits"`
		From time.Time `json:"from"`
		To   time.Time `json:"to"`
	}
	if c.ShouldBindJSON(&in) != nil {
		c.JSON(400, gin.H{"code": "INVALID_ARGUMENT"})
		return
	}
	if in.To.IsZero() {
		in.To = time.Now().UTC()
	}
	if in.From.IsZero() {
		in.From = in.To.Add(-24 * time.Hour)
	}
	if in.To.Before(in.From) || in.To.Sub(in.From) > 31*24*time.Hour {
		c.JSON(400, gin.H{"code": "INVALID_TIME_RANGE"})
		return
	}
	u := auth.CurrentUser(c)
	var id uuid.UUID
	err := h.pg.QueryRow(c, `INSERT INTO fx_exports(created_by,export_type,filters)VALUES($1,$2,jsonb_build_object('from',$3::text,'to',$4::text))RETURNING id`, u.ID, in.Type, in.From.Format(time.RFC3339Nano), in.To.Format(time.RFC3339Nano)).Scan(&id)
	if err != nil {
		c.JSON(500, gin.H{"code": "DATABASE_ERROR"})
		return
	}
	_, _ = h.pg.Exec(c, `INSERT INTO fx_audit_logs(actor_id,action,resource_type,resource_id)VALUES($1,'export.create','export',$2)`, u.ID, id.String())
	c.JSON(202, gin.H{"code": "ACCEPTED", "data": gin.H{"id": id, "status": "queued"}})
}

func (h *Handler) listExports(c *gin.Context) {
	u := auth.CurrentUser(c)
	rows, err := h.pg.Query(c, `SELECT id,export_type,status,row_count,error_message,created_at,expires_at FROM fx_exports WHERE created_by=$1 ORDER BY created_at DESC LIMIT 100`, u.ID)
	if err != nil {
		c.JSON(500, gin.H{"code": "DATABASE_ERROR"})
		return
	}
	defer rows.Close()
	out := []gin.H{}
	for rows.Next() {
		var id uuid.UUID
		var typ, status string
		var count int64
		var msg *string
		var created, expires time.Time
		if rows.Scan(&id, &typ, &status, &count, &msg, &created, &expires) == nil {
			out = append(out, gin.H{"id": id, "type": typ, "status": status, "row_count": count, "error": msg, "created_at": created, "expires_at": expires})
		}
	}
	c.JSON(200, gin.H{"code": "OK", "data": out})
}

func (h *Handler) downloadExport(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(400, gin.H{"code": "INVALID_ID"})
		return
	}
	u := auth.CurrentUser(c)
	var path, status string
	var expires time.Time
	err = h.pg.QueryRow(c, `SELECT COALESCE(object_path,''),status,expires_at FROM fx_exports WHERE id=$1 AND created_by=$2`, id, u.ID).Scan(&path, &status, &expires)
	if err != nil {
		c.JSON(404, gin.H{"code": "NOT_FOUND"})
		return
	}
	if status != "succeeded" || time.Now().After(expires) {
		c.JSON(409, gin.H{"code": "EXPORT_NOT_READY"})
		return
	}
	c.Header("Content-Disposition", `attachment; filename="flowx-`+id.String()+`.csv"`)
	_, _ = h.pg.Exec(c, `INSERT INTO fx_audit_logs(actor_id,action,resource_type,resource_id)VALUES($1,'export.download','export',$2)`, u.ID, id.String())
	c.File(path)
}

func (h *Handler) exportLoop(ctx context.Context) {
	t := time.NewTicker(2 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			h.runOneExport(ctx)
			h.expireExports(ctx)
		}
	}
}

func (h *Handler) runOneExport(ctx context.Context) {
	var id, creator uuid.UUID
	var typ, fromS, toS string
	err := h.pg.QueryRow(ctx, `UPDATE fx_exports SET status='running',updated_at=now() WHERE id=(SELECT id FROM fx_exports WHERE status='queued' ORDER BY created_at FOR UPDATE SKIP LOCKED LIMIT 1) RETURNING id,created_by,export_type,filters->>'from',filters->>'to'`).Scan(&id, &creator, &typ, &fromS, &toS)
	if err != nil {
		return
	}
	from, _ := time.Parse(time.RFC3339Nano, fromS)
	to, _ := time.Parse(time.RFC3339Nano, toS)
	dir := os.Getenv("FLOWX_EXPORT_DIR")
	if dir == "" {
		dir = "/data/exports"
	}
	if err = os.MkdirAll(dir, 0700); err != nil {
		h.failExport(ctx, id, err)
		return
	}
	path := filepath.Join(dir, id.String()+".csv")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		h.failExport(ctx, id, err)
		return
	}
	w := csv.NewWriter(f)
	var count int64
	var channelScope string
	_ = h.pg.QueryRow(ctx, `SELECT id::text FROM fx_channels WHERE login_user_id=$1`, creator).Scan(&channelScope)
	if typ == "clicks" || typ == "visits" {
		err = w.Write([]string{"occurred_at", "visit_id", "channel_id", "customer_id", "link_id", "customer_link_id", "device", "os", "browser", "visit_kind", "open_mode", "ip_seq", "overflow", "billed_ip", "risk_score", "revenue", "cost"})
		if err == nil {
			var rows interface {
				Next() bool
				Scan(...any) error
				Close() error
			}
			rows, err = h.ch.Query(ctx, `SELECT toString(event_time),toString(visit_id),toString(channel_id),toString(customer_id),toString(link_id),toString(customer_link_id),device_type,os,browser,visit_kind,open_mode,toString(ip_seq),toString(overflow),toString(billed_ip),toString(risk_score),toString(revenue),toString(cost) FROM visit_events WHERE event_time>=? AND event_time<? AND (?='' OR channel_id=toUUIDOrZero(?)) ORDER BY event_time`, from, to, channelScope, channelScope)
			if err == nil {
				defer rows.Close()
				for rows.Next() {
					vals := make([]string, 17)
					if rows.Scan(&vals[0], &vals[1], &vals[2], &vals[3], &vals[4], &vals[5], &vals[6], &vals[7], &vals[8], &vals[9], &vals[10], &vals[11], &vals[12], &vals[13], &vals[14], &vals[15], &vals[16]) == nil {
						_ = w.Write(vals)
						count++
					}
				}
			}
		}
	} else {
		err = w.Write([]string{"occurred_at", "conversion_id", "click_id", "advertiser_id", "channel_id", "offer_id", "order_id", "event_type", "status", "amount", "payout", "currency"})
		if err == nil {
			rows, e := h.pg.Query(ctx, `SELECT occurred_at::text,id::text,click_id::text,advertiser_id::text,COALESCE(channel_id::text,''),COALESCE(offer_id::text,''),advertiser_order_id,event_type,status,amount::text,payout::text,currency FROM fx_conversions WHERE occurred_at>=$1 AND occurred_at<$2 AND($3='' OR channel_id=$3::uuid) ORDER BY occurred_at`, from, to, channelScope)
			err = e
			if err == nil {
				defer rows.Close()
				for rows.Next() {
					vals := make([]string, 12)
					if rows.Scan(&vals[0], &vals[1], &vals[2], &vals[3], &vals[4], &vals[5], &vals[6], &vals[7], &vals[8], &vals[9], &vals[10], &vals[11]) == nil {
						_ = w.Write(vals)
						count++
					}
				}
			}
		}
	}
	w.Flush()
	if e := w.Error(); err == nil {
		err = e
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		_ = os.Remove(path)
		h.failExport(ctx, id, err)
		return
	}
	_, _ = h.pg.Exec(ctx, `UPDATE fx_exports SET status='succeeded',object_path=$2,row_count=$3,updated_at=now()WHERE id=$1`, id, path, count)
}
func (h *Handler) failExport(ctx context.Context, id uuid.UUID, err error) {
	_, _ = h.pg.Exec(ctx, `UPDATE fx_exports SET status='failed',error_message=$2,updated_at=now()WHERE id=$1`, id, err.Error())
}
func (h *Handler) expireExports(ctx context.Context) {
	rows, err := h.pg.Query(ctx, `UPDATE fx_exports SET status='expired',updated_at=now()WHERE status='succeeded' AND expires_at<now()RETURNING object_path`)
	if err != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var p string
		if rows.Scan(&p) == nil {
			_ = os.Remove(p)
		}
	}
}
