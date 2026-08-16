package conversion

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"flowx/backend/internal/controlapi/auth"
	"flowx/backend/pkg/events"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/twmb/franz-go/pkg/kgo"
)

func (h *Handler) registerPostbacks(r *gin.RouterGroup) {
	r.POST("/postback-templates", h.createPostback)
	r.PATCH("/postback-templates/:id", h.updatePostback)
	r.POST("/postback-templates/:id/status", h.postbackStatus)
	r.POST("/postback-templates/test", h.testPostback)
	r.POST("/postback-deliveries/:id/retry", h.retryDelivery)
}
func (h *Handler) updatePostback(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(400, gin.H{"code": "INVALID_ID"})
		return
	}
	var in struct {
		Name        string `json:"name" binding:"required,max=160"`
		URLTemplate string `json:"url_template" binding:"required,max=2048"`
		Method      string `json:"http_method" binding:"required,oneof=GET POST"`
	}
	if c.ShouldBindJSON(&in) != nil || !validTemplate(in.URLTemplate) {
		c.JSON(400, gin.H{"code": "INVALID_ARGUMENT"})
		return
	}
	tag, err := h.db.Exec(c, `UPDATE fx_postback_templates SET name=$2,http_method=$3,url_template=$4,updated_at=now() WHERE id=$1`, id, in.Name, in.Method, in.URLTemplate)
	if err != nil || tag.RowsAffected() == 0 {
		c.JSON(404, gin.H{"code": "NOT_FOUND"})
		return
	}
	u := auth.CurrentUser(c)
	_, _ = h.db.Exec(c, `INSERT INTO fx_audit_logs(actor_id,action,resource_type,resource_id)VALUES($1,'postback_template.update','postback_template',$2)`, u.ID, id.String())
	c.JSON(200, gin.H{"code": "OK"})
}
func (h *Handler) postbackStatus(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(400, gin.H{"code": "INVALID_ID"})
		return
	}
	var in struct {
		Status string `json:"status" binding:"required,oneof=active disabled"`
	}
	if c.ShouldBindJSON(&in) != nil {
		c.JSON(400, gin.H{"code": "INVALID_ARGUMENT"})
		return
	}
	tag, err := h.db.Exec(c, `UPDATE fx_postback_templates SET status=$2,updated_at=now() WHERE id=$1`, id, in.Status)
	if err != nil || tag.RowsAffected() == 0 {
		c.JSON(404, gin.H{"code": "NOT_FOUND"})
		return
	}
	u := auth.CurrentUser(c)
	_, _ = h.db.Exec(c, `INSERT INTO fx_audit_logs(actor_id,action,resource_type,resource_id)VALUES($1,'postback_template.status','postback_template',$2)`, u.ID, id.String())
	c.JSON(200, gin.H{"code": "OK"})
}
func (h *Handler) registerPostbackRead(r *gin.RouterGroup) {
	r.GET("/postback-templates", h.listPostbacks)
	r.GET("/postback-deliveries", h.listDeliveries)
}
func (h *Handler) createPostback(c *gin.Context) {
	var in struct {
		ChannelID   uuid.UUID `json:"channel_id" binding:"required"`
		Name        string    `json:"name" binding:"required,max=160"`
		URLTemplate string    `json:"url_template" binding:"required,max=2048"`
		Method      string    `json:"http_method" binding:"required,oneof=GET POST"`
	}
	if c.ShouldBindJSON(&in) != nil || !validTemplate(in.URLTemplate) {
		c.JSON(400, gin.H{"code": "INVALID_ARGUMENT"})
		return
	}
	secret := make([]byte, 32)
	_, _ = rand.Read(secret)
	sealed, err := sealSecret(secret)
	if err != nil {
		c.JSON(500, gin.H{"code": "ENCRYPTION_ERROR"})
		return
	}
	var id uuid.UUID
	if h.db.QueryRow(c, `INSERT INTO fx_postback_templates(owner_type,owner_id,direction,name,http_method,url_template,secret_ciphertext)VALUES('channel',$1,'outgoing',$2,$3,$4,$5)RETURNING id`, in.ChannelID, in.Name, in.Method, in.URLTemplate, sealed).Scan(&id) != nil {
		c.JSON(409, gin.H{"code": "DATABASE_CONSTRAINT"})
		return
	}
	c.JSON(201, gin.H{"code": "OK", "data": gin.H{"id": id, "signing_secret": base64.RawURLEncoding.EncodeToString(secret)}})
}
func validTemplate(raw string) bool {
	probe := render(raw, uuid.Nil.String(), "test", "0", uuid.Nil.String())
	u, e := url.Parse(probe)
	return e == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil
}
func (h *Handler) listPostbacks(c *gin.Context) {
	scope := h.channelScope(c)
	if scope == "!" {
		return
	}
	rows, err := h.db.Query(c, `SELECT id,owner_id,name,http_method,url_template,status,created_at FROM fx_postback_templates WHERE owner_type='channel'AND($1='' OR owner_id=$1::uuid)ORDER BY created_at DESC LIMIT 100`, scope)
	if err != nil {
		c.JSON(500, gin.H{"code": "DATABASE_ERROR"})
		return
	}
	defer rows.Close()
	out := []gin.H{}
	for rows.Next() {
		var id, owner uuid.UUID
		var name, method, target, status string
		var at time.Time
		if rows.Scan(&id, &owner, &name, &method, &target, &status, &at) == nil {
			out = append(out, gin.H{"id": id, "channel_id": owner, "name": name, "http_method": method, "url_template": target, "status": status, "created_at": at})
		}
	}
	c.JSON(200, gin.H{"code": "OK", "data": out})
}
func (h *Handler) testPostback(c *gin.Context) {
	var in struct {
		URLTemplate string `json:"url_template"`
	}
	if c.ShouldBindJSON(&in) != nil || !validTemplate(in.URLTemplate) {
		c.JSON(400, gin.H{"code": "INVALID_TEMPLATE"})
		return
	}
	c.JSON(200, gin.H{"code": "OK", "data": gin.H{"preview": render(in.URLTemplate, uuid.NewString(), "test-order", "10.00", uuid.NewString())}})
}
func render(t, click, order, amount, conversion string) string {
	return strings.NewReplacer("{click_id}", url.QueryEscape(click), "{order_id}", url.QueryEscape(order), "{amount}", url.QueryEscape(amount), "{conversion_id}", url.QueryEscape(conversion)).Replace(t)
}
func (h *Handler) deliveryLoop(ctx context.Context) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			h.deliverOne(ctx)
		}
	}
}
func (h *Handler) deliverOne(ctx context.Context) {
	started := time.Now()
	var delivery, conversion, channel uuid.UUID
	var method, template, click, order, amount string
	var attempt uint8
	var secret []byte
	err := h.db.QueryRow(ctx, `UPDATE fx_postback_deliveries d SET status='running',attempt_count=attempt_count+1,updated_at=now() FROM fx_postback_templates t,fx_conversions c WHERE d.id=(SELECT id FROM fx_postback_deliveries WHERE status IN('queued','failed')AND COALESCE(next_attempt_at,now())<=now()AND attempt_count<3 ORDER BY created_at FOR UPDATE SKIP LOCKED LIMIT 1)AND t.id=d.template_id AND c.id=d.conversion_id RETURNING d.id,c.id,t.owner_id,d.attempt_count,t.http_method,t.url_template,c.click_id::text,c.advertiser_order_id,c.payout::text,t.secret_ciphertext`).Scan(&delivery, &conversion, &channel, &attempt, &method, &template, &click, &order, &amount, &secret)
	if err != nil {
		return
	}
	secret, err = openSecret(secret)
	if err != nil {
		_, _ = h.db.Exec(ctx, `UPDATE fx_postback_deliveries SET status='failed',last_error='secret decrypt failed',updated_at=now()WHERE id=$1`, delivery)
		return
	}
	target := render(template, click, order, amount, conversion.String())
	client, err := publicClient(ctx, target)
	status := 0
	if err == nil {
		req, _ := http.NewRequestWithContext(ctx, method, target, nil)
		mac := hmac.New(sha256.New, secret)
		_, _ = mac.Write([]byte(target))
		req.Header.Set("X-FlowX-Signature", hex.EncodeToString(mac.Sum(nil)))
		req.Header.Set("X-FlowX-Delivery-ID", delivery.String())
		resp, doErr := client.Do(req)
		if doErr != nil {
			err = doErr
		} else {
			status = resp.StatusCode
			_, _ = io.CopyN(io.Discard, resp.Body, 4096)
			resp.Body.Close()
			if status < 200 || status >= 300 {
				err = fmt.Errorf("http status %d", status)
			}
		}
	}
	if err == nil {
		_, _ = h.db.Exec(ctx, `UPDATE fx_postback_deliveries SET status='succeeded',last_http_status=$2,last_error=NULL,updated_at=now()WHERE id=$1`, delivery, status)
	} else {
		_, _ = h.db.Exec(ctx, `UPDATE fx_postback_deliveries SET status='failed',last_http_status=$2,last_error=$3,next_attempt_at=now()+make_interval(secs=>power(5,attempt_count)::int),updated_at=now()WHERE id=$1`, delivery, status, err.Error())
	}
	errorClass := ""
	eventStatus := "succeeded"
	if err != nil {
		eventStatus = "failed"
		errorClass = "delivery_error"
	}
	payload, _ := json.Marshal(events.Postback{SchemaVersion: events.SchemaVersion, EventID: uuid.NewString(), OccurredAt: time.Now().UTC(), DeliveryID: delivery.String(), ConversionID: conversion.String(), ChannelID: channel.String(), Status: eventStatus, Attempt: attempt, HTTPStatus: uint16(status), LatencyMS: uint32(time.Since(started).Milliseconds()), ErrorClass: errorClass})
	h.kafka.Produce(ctx, &kgo.Record{Topic: "postback.events.v1", Key: []byte(channel.String()), Value: payload}, nil)
}
func publicClient(ctx context.Context, raw string) (*http.Client, error) {
	u, e := url.Parse(raw)
	if e != nil || u.Scheme != "https" {
		return nil, fmt.Errorf("invalid url")
	}
	ips, e := net.DefaultResolver.LookupNetIP(ctx, "ip", u.Hostname())
	if e != nil || len(ips) == 0 {
		return nil, fmt.Errorf("dns failure")
	}
	var selected netip.Addr
	for _, ip := range ips {
		if ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsUnspecified() {
			return nil, fmt.Errorf("private destination")
		}
		if !selected.IsValid() {
			selected = ip
		}
	}
	port := u.Port()
	if port == "" {
		port = "443"
	}
	d := net.Dialer{Timeout: 2 * time.Second}
	tr := &http.Transport{Proxy: nil, DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
		return d.DialContext(ctx, network, net.JoinHostPort(selected.String(), port))
	}, DisableKeepAlives: true}
	return &http.Client{Timeout: 4 * time.Second, Transport: tr, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}, nil
}
func (h *Handler) listDeliveries(c *gin.Context) {
	scope := h.channelScope(c)
	if scope == "!" {
		return
	}
	rows, err := h.db.Query(c, `SELECT d.id,d.conversion_id,d.template_id,d.status,d.attempt_count,d.next_attempt_at,d.last_http_status,d.last_error,d.created_at FROM fx_postback_deliveries d JOIN fx_postback_templates t ON t.id=d.template_id WHERE($1='' OR t.owner_id=$1::uuid)ORDER BY d.created_at DESC LIMIT 200`, scope)
	if err != nil {
		c.JSON(500, gin.H{"code": "DATABASE_ERROR"})
		return
	}
	defer rows.Close()
	out := []gin.H{}
	for rows.Next() {
		var id, cid, tid uuid.UUID
		var status string
		var attempts int16
		var next *time.Time
		var httpStatus *int
		var last *string
		var at time.Time
		if rows.Scan(&id, &cid, &tid, &status, &attempts, &next, &httpStatus, &last, &at) == nil {
			out = append(out, gin.H{"id": id, "conversion_id": cid, "template_id": tid, "status": status, "attempt_count": attempts, "next_attempt_at": next, "last_http_status": httpStatus, "last_error": last, "created_at": at})
		}
	}
	c.JSON(200, gin.H{"code": "OK", "data": out})
}
func (h *Handler) channelScope(c *gin.Context) string {
	u := auth.CurrentUser(c)
	if u.RoleCode != "channel" {
		return ""
	}
	var id string
	if h.db.QueryRow(c, `SELECT id::text FROM fx_channels WHERE login_user_id=$1`, u.ID).Scan(&id) != nil {
		c.JSON(403, gin.H{"code": "CHANNEL_SCOPE_MISSING"})
		return "!"
	}
	return id
}
func (h *Handler) retryDelivery(c *gin.Context) {
	id, e := uuid.Parse(c.Param("id"))
	if e != nil {
		c.JSON(400, gin.H{"code": "INVALID_ID"})
		return
	}
	tag, e := h.db.Exec(c, `UPDATE fx_postback_deliveries SET status='queued',attempt_count=0,next_attempt_at=now(),last_error=NULL,updated_at=now()WHERE id=$1`, id)
	if e != nil || tag.RowsAffected() == 0 {
		c.JSON(404, gin.H{"code": "NOT_FOUND"})
		return
	}
	c.JSON(200, gin.H{"code": "OK"})
}
