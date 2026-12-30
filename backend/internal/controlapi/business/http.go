package business

import (
	"context"
	"database/sql"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"flowx/backend/internal/controlapi/auth"
	_ "github.com/ClickHouse/clickhouse-go/v2"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"github.com/twmb/franz-go/pkg/kgo"
)

type Handler struct {
	db     *pgxpool.Pool
	audit  *auth.Service
	cancel context.CancelFunc
	redis  *redis.Client
	kafka  *kgo.Client
	ch     *sql.DB
}

func New(db *pgxpool.Pool, audit *auth.Service) *Handler {
	ctx, cancel := context.WithCancel(context.Background())
	rdb := redis.NewClient(&redis.Options{Addr: businessEnv("FLOWX_VALKEY_ADDR", "valkey:6379")})
	kafka, _ := kgo.NewClient(kgo.SeedBrokers(businessEnv("FLOWX_KAFKA_BROKERS", "kafka:9092")))
	ch, _ := sql.Open("clickhouse", businessEnv("FLOWX_CLICKHOUSE_DSN", "clickhouse://flowx:change-me-local-only@clickhouse:9000/flowx"))
	h := &Handler{db: db, audit: audit, cancel: cancel, redis: rdb, kafka: kafka, ch: ch}
	_, _ = db.Exec(ctx, `UPDATE fx_jobs SET status='queued',updated_at=now()WHERE job_type IN('link_batch_create','promo_batch_create') AND status='running' AND updated_at<now()-interval '5 minutes'`)
	go h.healthLoop(ctx)
	go h.jobLoop(ctx)
	go h.deletionLoop(ctx)
	go h.relayLoop(ctx)
	return h
}
func (h *Handler) Close() {
	h.cancel()
	_ = h.redis.Close()
	if h.kafka != nil {
		h.kafka.Close()
	}
	if h.ch != nil {
		_ = h.ch.Close()
	}
}
func businessEnv(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

func (h *Handler) Register(r *gin.RouterGroup) {
	h.registerRelayRoutes(r)
	r.POST("/channels", h.createChannel)
	r.GET("/channels/:id", h.getChannel)
	r.GET("/channels/:id/impact", h.channelImpact)
	r.PATCH("/channels/:id", h.updateChannel)
	r.POST("/channels/:id/status", h.channelStatus)
	r.GET("/jobs", h.listJobs)
	r.POST("/jobs/:id/cancel", h.cancelJob)
	r.GET("/jobs/:id/download", h.downloadJob)
	h.registerRiskRoutes(r)
	h.registerBackupRoutes(r)
	h.registerUserRoutes(r)
	h.registerPrivacyRoutes(r)
}
func (h *Handler) dashboardAlerts(c *gin.Context) {
	counts := gin.H{}
	queries := map[string]string{
		"domain_errors":      `SELECT count(*) FROM fx_entry_domains WHERE status NOT IN('active')`,
		"destination_errors": `SELECT count(*) FROM fx_customer_links WHERE status='unhealthy'`,
		"postback_failures":  `SELECT count(*) FROM fx_telegram_outbox WHERE status='failed'`,
		"job_failures":       `SELECT count(*) FROM fx_jobs WHERE status='failed'`,
	}
	for key, query := range queries {
		var count int64
		if err := h.db.QueryRow(c, query).Scan(&count); err != nil {
			c.JSON(500, gin.H{"code": "DATABASE_ERROR"})
			return
		}
		counts[key] = count
	}
	ok(c, counts)
}
func (h *Handler) advertiserImpact(c *gin.Context) {
	id, yes := pathID(c)
	if !yes {
		return
	}
	var offers, destinations, links int64
	err := h.db.QueryRow(c, `SELECT (SELECT count(*) FROM fx_offers WHERE advertiser_id=$1),(SELECT count(*) FROM fx_destinations d JOIN fx_offers o ON o.id=d.offer_id WHERE o.advertiser_id=$1),(SELECT count(*) FROM fx_tracking_links l JOIN fx_offers o ON o.id=l.offer_id WHERE o.advertiser_id=$1)`, id).Scan(&offers, &destinations, &links)
	if dbError(c, err) {
		return
	}
	ok(c, gin.H{"offers": offers, "destinations": destinations, "links": links})
}
func (h *Handler) channelImpact(c *gin.Context) {
	id, yes := pathID(c)
	if !yes {
		return
	}
	var links int64
	err := h.db.QueryRow(c, `SELECT count(*) FROM fx_promo_links WHERE channel_id=$1`, id).Scan(&links)
	if dbError(c, err) {
		return
	}
	ok(c, gin.H{"links": links, "conversions": 0})
}
func (h *Handler) offerImpact(c *gin.Context) {
	id, yes := pathID(c)
	if !yes {
		return
	}
	var destinations, links, conversions int64
	err := h.db.QueryRow(c, `SELECT (SELECT count(*) FROM fx_destinations WHERE offer_id=$1),(SELECT count(*) FROM fx_tracking_links WHERE offer_id=$1),(SELECT count(*) FROM fx_conversions WHERE offer_id=$1)`, id).Scan(&destinations, &links, &conversions)
	if dbError(c, err) {
		return
	}
	ok(c, gin.H{"destinations": destinations, "links": links, "conversions": conversions})
}
func (h *Handler) systemStatus(c *gin.Context) {
	checks := gin.H{}
	ctx, cancel := context.WithTimeout(c, 2*time.Second)
	defer cancel()
	checks["postgres"] = h.db.Ping(ctx) == nil
	checks["valkey"] = h.redis.Ping(ctx).Err() == nil
	checks["kafka"] = h.kafka != nil && h.kafka.Ping(ctx) == nil
	checks["clickhouse"] = h.ch != nil && h.ch.PingContext(ctx) == nil
	healthy := true
	for _, v := range checks {
		if ok, _ := v.(bool); !ok {
			healthy = false
		}
	}
	ok(c, gin.H{"healthy": healthy, "dependencies": checks, "checked_at": time.Now().UTC()})
}

type advertiser struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Status      string    `json:"status"`
	ContactName string    `json:"contact_name"`
	Remark      string    `json:"remark"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}
type advertiserInput struct {
	Name        string `json:"name" binding:"required,max=160"`
	ContactName string `json:"contact_name" binding:"max=100"`
	Remark      string `json:"remark" binding:"max=2000"`
}

func (h *Handler) createAdvertiser(c *gin.Context) {
	var in advertiserInput
	if !bind(c, &in) {
		return
	}
	var v advertiser
	err := h.db.QueryRow(c, `INSERT INTO fx_advertisers(name,contact_name,remark) VALUES($1,$2,$3) RETURNING id,name,status,COALESCE(contact_name,''),COALESCE(remark,''),created_at,updated_at`, strings.TrimSpace(in.Name), in.ContactName, in.Remark).Scan(&v.ID, &v.Name, &v.Status, &v.ContactName, &v.Remark, &v.CreatedAt, &v.UpdatedAt)
	if dbError(c, err) {
		return
	}
	h.log(c, "advertiser.create", "advertiser", v.ID)
	created(c, v)
}
func (h *Handler) listAdvertisers(c *gin.Context) {
	limit := pageLimit(c)
	status := c.Query("status")
	name := c.Query("name")
	var total int64
	if dbError(c, h.db.QueryRow(c, `SELECT count(*) FROM fx_advertisers WHERE($1='' OR status=$1)AND($2='' OR name ILIKE $2||'%')`, status, name).Scan(&total)) {
		return
	}
	rows, err := h.db.Query(c, `SELECT id,name,status,COALESCE(contact_name,''),COALESCE(remark,''),created_at,updated_at FROM fx_advertisers WHERE($1='' OR status=$1)AND($2='' OR name ILIKE $2||'%') ORDER BY created_at DESC,id DESC LIMIT $3 OFFSET $4`, status, name, limit, pageOffset(c))
	if dbError(c, err) {
		return
	}
	defer rows.Close()
	items := []advertiser{}
	for rows.Next() {
		var v advertiser
		if rows.Scan(&v.ID, &v.Name, &v.Status, &v.ContactName, &v.Remark, &v.CreatedAt, &v.UpdatedAt) == nil {
			items = append(items, v)
		}
	}
	pagedOK(c, items, total)
}
func (h *Handler) getAdvertiser(c *gin.Context) {
	id, okID := pathID(c)
	if !okID {
		return
	}
	var v advertiser
	err := h.db.QueryRow(c, `SELECT id,name,status,COALESCE(contact_name,''),COALESCE(remark,''),created_at,updated_at FROM fx_advertisers WHERE id=$1`, id).Scan(&v.ID, &v.Name, &v.Status, &v.ContactName, &v.Remark, &v.CreatedAt, &v.UpdatedAt)
	if notFound(c, err) {
		return
	}
	ok(c, v)
}
func (h *Handler) updateAdvertiser(c *gin.Context) {
	id, yes := pathID(c)
	if !yes {
		return
	}
	var in advertiserInput
	if !bind(c, &in) {
		return
	}
	tag, err := h.db.Exec(c, `UPDATE fx_advertisers SET name=$2,contact_name=$3,remark=$4,updated_at=now() WHERE id=$1`, id, strings.TrimSpace(in.Name), in.ContactName, in.Remark)
	if dbExec(c, tag, err) {
		return
	}
	h.log(c, "advertiser.update", "advertiser", id)
	h.getAdvertiser(c)
}
func (h *Handler) advertiserStatus(c *gin.Context) { h.status(c, "fx_advertisers", "advertiser") }

type channel struct {
	ID                  uuid.UUID  `json:"id"`
	Name                string     `json:"name"`
	Status              string     `json:"status"`
	DefaultCost         string     `json:"default_cost"`
	OpenMode            string     `json:"open_mode"`
	ReferrerMode        string     `json:"referrer_mode"`
	ReferrerDomain      string     `json:"referrer_domain"`
	PageObfuscate       bool       `json:"page_obfuscate"`
	StatsKeepPlain      bool       `json:"stats_keep_plain"`
	RotateEnabled       bool       `json:"rotate_enabled"`
	RotateIntervalHours int        `json:"rotate_interval_hours"`
	RotateCount         int        `json:"rotate_count"`
	RetainEnabled       bool       `json:"retain_enabled"`
	LoginUserID         *uuid.UUID `json:"login_user_id"`
	CreatedAt           time.Time  `json:"created_at"`
	UpdatedAt           time.Time  `json:"updated_at"`
}
type channelInput struct {
	Name                string `json:"name" binding:"required,max=160"`
	DefaultCost         string `json:"default_cost" binding:"required"`
	OpenMode            string `json:"open_mode"`
	ReferrerMode        string `json:"referrer_mode"`
	ReferrerDomain      string `json:"referrer_domain"`
	PageObfuscate       bool   `json:"page_obfuscate"`
	StatsKeepPlain      *bool  `json:"stats_keep_plain"`
	RotateEnabled       bool   `json:"rotate_enabled"`
	RotateIntervalHours int    `json:"rotate_interval_hours"`
	RotateCount         int    `json:"rotate_count"`
	RetainEnabled       *bool  `json:"retain_enabled"`
}

func (h *Handler) createChannel(c *gin.Context) {
	var in channelInput
	if !bind(c, &in) {
		return
	}
	var v channel
	openMode, referrerMode := in.OpenMode, in.ReferrerMode
	if openMode == "" {
		openMode = "iframe"
	}
	if referrerMode == "" {
		referrerMode = "pass"
	}
	if referrerMode == "fixed" && strings.TrimSpace(in.ReferrerDomain) == "" {
		c.JSON(400, gin.H{"code": "REFERRER_DOMAIN_REQUIRED"})
		return
	}
	keepPlain, retain := true, true
	if in.StatsKeepPlain != nil {
		keepPlain = *in.StatsKeepPlain
	}
	if in.RetainEnabled != nil {
		retain = *in.RetainEnabled
	}
	interval, count := in.RotateIntervalHours, in.RotateCount
	if interval < 1 {
		interval = 24
	}
	if count < 1 {
		count = 1
	}
	err := h.db.QueryRow(c, `INSERT INTO fx_channels(name,default_cost,open_mode,referrer_mode,referrer_domain,page_obfuscate,stats_keep_plain,rotate_enabled,rotate_interval_hours,rotate_count,retain_enabled)VALUES($1,$2::numeric,$3,$4,$5,$6,$7,$8,$9,$10,$11)RETURNING id,name,status,default_cost::text,open_mode,referrer_mode,referrer_domain,page_obfuscate,stats_keep_plain,rotate_enabled,rotate_interval_hours,rotate_count,retain_enabled,login_user_id,created_at,updated_at`, strings.TrimSpace(in.Name), in.DefaultCost, openMode, referrerMode, in.ReferrerDomain, in.PageObfuscate, keepPlain, in.RotateEnabled, interval, count, retain).Scan(&v.ID, &v.Name, &v.Status, &v.DefaultCost, &v.OpenMode, &v.ReferrerMode, &v.ReferrerDomain, &v.PageObfuscate, &v.StatsKeepPlain, &v.RotateEnabled, &v.RotateIntervalHours, &v.RotateCount, &v.RetainEnabled, &v.LoginUserID, &v.CreatedAt, &v.UpdatedAt)
	if dbError(c, err) {
		return
	}
	h.log(c, "channel.create", "channel", v.ID)
	created(c, v)
}
func (h *Handler) listChannels(c *gin.Context) {
	status, name := c.Query("status"), c.Query("name")
	scope := ""
	if u := auth.CurrentUser(c); u.RoleCode == "channel" {
		_ = h.db.QueryRow(c, `SELECT id::text FROM fx_channels WHERE login_user_id=$1`, u.ID).Scan(&scope)
		if scope == "" {
			c.JSON(403, gin.H{"code": "CHANNEL_SCOPE_MISSING"})
			return
		}
	}
	var total int64
	if dbError(c, h.db.QueryRow(c, `SELECT count(*) FROM fx_channels WHERE($1='' OR status=$1)AND($2='' OR name ILIKE $2||'%')AND($3='' OR id=$3::uuid)`, status, name, scope).Scan(&total)) {
		return
	}
	rows, err := h.db.Query(c, `SELECT id,name,status,default_cost::text,open_mode,referrer_mode,referrer_domain,page_obfuscate,stats_keep_plain,rotate_enabled,rotate_interval_hours,rotate_count,retain_enabled,login_user_id,created_at,updated_at FROM fx_channels WHERE($1='' OR status=$1)AND($2='' OR name ILIKE $2||'%')AND($3='' OR id=$3::uuid)ORDER BY created_at DESC,id DESC LIMIT $4 OFFSET $5`, status, name, scope, pageLimit(c), pageOffset(c))
	if dbError(c, err) {
		return
	}
	defer rows.Close()
	items := []channel{}
	for rows.Next() {
		var v channel
		if rows.Scan(&v.ID, &v.Name, &v.Status, &v.DefaultCost, &v.OpenMode, &v.ReferrerMode, &v.ReferrerDomain, &v.PageObfuscate, &v.StatsKeepPlain, &v.RotateEnabled, &v.RotateIntervalHours, &v.RotateCount, &v.RetainEnabled, &v.LoginUserID, &v.CreatedAt, &v.UpdatedAt) == nil {
			items = append(items, v)
		}
	}
	pagedOK(c, items, total)
}
func (h *Handler) getChannel(c *gin.Context) {
	id, yes := pathID(c)
	if !yes {
		return
	}
	var v channel
	err := h.db.QueryRow(c, `SELECT id,name,status,default_cost::text,open_mode,referrer_mode,referrer_domain,page_obfuscate,stats_keep_plain,rotate_enabled,rotate_interval_hours,rotate_count,retain_enabled,login_user_id,created_at,updated_at FROM fx_channels WHERE id=$1`, id).Scan(&v.ID, &v.Name, &v.Status, &v.DefaultCost, &v.OpenMode, &v.ReferrerMode, &v.ReferrerDomain, &v.PageObfuscate, &v.StatsKeepPlain, &v.RotateEnabled, &v.RotateIntervalHours, &v.RotateCount, &v.RetainEnabled, &v.LoginUserID, &v.CreatedAt, &v.UpdatedAt)
	if notFound(c, err) {
		return
	}
	ok(c, v)
}
func (h *Handler) updateChannel(c *gin.Context) {
	id, yes := pathID(c)
	if !yes {
		return
	}
	var in channelInput
	if !bind(c, &in) {
		return
	}
	openMode, referrerMode := in.OpenMode, in.ReferrerMode
	if openMode == "" {
		openMode = "iframe"
	}
	if referrerMode == "" {
		referrerMode = "pass"
	}
	if referrerMode == "fixed" && strings.TrimSpace(in.ReferrerDomain) == "" {
		c.JSON(400, gin.H{"code": "REFERRER_DOMAIN_REQUIRED"})
		return
	}
	keepPlain, retain := true, true
	if in.StatsKeepPlain != nil {
		keepPlain = *in.StatsKeepPlain
	}
	if in.RetainEnabled != nil {
		retain = *in.RetainEnabled
	}
	interval, count := in.RotateIntervalHours, in.RotateCount
	if interval < 1 {
		interval = 24
	}
	if count < 1 {
		count = 1
	}
	tag, err := h.db.Exec(c, `UPDATE fx_channels SET name=$2,default_cost=$3::numeric,open_mode=$4,referrer_mode=$5,referrer_domain=$6,page_obfuscate=$7,stats_keep_plain=$8,rotate_enabled=$9,rotate_interval_hours=$10,rotate_count=$11,retain_enabled=$12,updated_at=now()WHERE id=$1`, id, strings.TrimSpace(in.Name), in.DefaultCost, openMode, referrerMode, in.ReferrerDomain, in.PageObfuscate, keepPlain, in.RotateEnabled, interval, count, retain)
	if dbExec(c, tag, err) {
		return
	}
	h.log(c, "channel.update", "channel", id)
	h.getChannel(c)
}
func (h *Handler) channelStatus(c *gin.Context) { h.status(c, "fx_channels", "channel") }

type offer struct {
	ID                 uuid.UUID `json:"id"`
	AdvertiserID       uuid.UUID `json:"advertiser_id"`
	Name               string    `json:"name"`
	Status             string    `json:"status"`
	BillingType        string    `json:"billing_type"`
	Revenue            string    `json:"revenue_amount"`
	Cost               string    `json:"default_cost_amount"`
	Currency           string    `json:"currency"`
	DailyBudget        *string   `json:"daily_budget"`
	DailyClickCap      *int64    `json:"daily_click_cap"`
	DailyConversionCap *int64    `json:"daily_conversion_cap"`
	AttributionHours   int       `json:"attribution_window_hours"`
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`
}
type offerInput struct {
	AdvertiserID       uuid.UUID `json:"advertiser_id" binding:"required"`
	Name               string    `json:"name" binding:"required,max=200"`
	BillingType        string    `json:"billing_type" binding:"required,oneof=cpc cpa cpl cps revshare"`
	Revenue            string    `json:"revenue_amount" binding:"required"`
	Cost               string    `json:"default_cost_amount" binding:"required"`
	Currency           string    `json:"currency" binding:"required,len=3"`
	DailyBudget        *string   `json:"daily_budget"`
	DailyClickCap      *int64    `json:"daily_click_cap"`
	DailyConversionCap *int64    `json:"daily_conversion_cap"`
	AttributionHours   int       `json:"attribution_window_hours" binding:"min=1,max=8760"`
}

const offerColumns = `id,advertiser_id,name,status,billing_type,revenue_amount::text,default_cost_amount::text,currency,CASE WHEN daily_budget IS NULL THEN NULL ELSE daily_budget::text END,daily_click_cap,daily_conversion_cap,attribution_window_hours,created_at,updated_at`

func scanOffer(row interface{ Scan(...any) error }, v *offer) error {
	return row.Scan(&v.ID, &v.AdvertiserID, &v.Name, &v.Status, &v.BillingType, &v.Revenue, &v.Cost, &v.Currency, &v.DailyBudget, &v.DailyClickCap, &v.DailyConversionCap, &v.AttributionHours, &v.CreatedAt, &v.UpdatedAt)
}
func (h *Handler) createOffer(c *gin.Context) {
	var in offerInput
	if !bind(c, &in) {
		return
	}
	if in.AttributionHours == 0 {
		in.AttributionHours = 720
	}
	var v offer
	err := scanOffer(h.db.QueryRow(c, `INSERT INTO fx_offers(advertiser_id,name,billing_type,revenue_amount,default_cost_amount,currency,daily_budget,daily_click_cap,daily_conversion_cap,attribution_window_hours)VALUES($1,$2,$3,$4::numeric,$5::numeric,upper($6),$7::numeric,$8,$9,$10)RETURNING `+offerColumns, in.AdvertiserID, strings.TrimSpace(in.Name), in.BillingType, in.Revenue, in.Cost, in.Currency, in.DailyBudget, in.DailyClickCap, in.DailyConversionCap, in.AttributionHours), &v)
	if dbError(c, err) {
		return
	}
	h.log(c, "offer.create", "offer", v.ID)
	created(c, v)
}
func (h *Handler) listOffers(c *gin.Context) {
	adv := nullableUUID(c.Query("advertiser_id"))
	status, name := c.Query("status"), c.Query("name")
	var total int64
	if dbError(c, h.db.QueryRow(c, `SELECT count(*) FROM fx_offers WHERE($1::uuid IS NULL OR advertiser_id=$1)AND($2='' OR status=$2)AND($3='' OR name ILIKE $3||'%')`, adv, status, name).Scan(&total)) {
		return
	}
	rows, err := h.db.Query(c, `SELECT `+offerColumns+` FROM fx_offers WHERE($1::uuid IS NULL OR advertiser_id=$1)AND($2='' OR status=$2)AND($3='' OR name ILIKE $3||'%')ORDER BY created_at DESC,id DESC LIMIT $4 OFFSET $5`, adv, status, name, pageLimit(c), pageOffset(c))
	if dbError(c, err) {
		return
	}
	defer rows.Close()
	items := []offer{}
	for rows.Next() {
		var v offer
		if scanOffer(rows, &v) == nil {
			items = append(items, v)
		}
	}
	pagedOK(c, items, total)
}
func (h *Handler) getOffer(c *gin.Context) {
	id, yes := pathID(c)
	if !yes {
		return
	}
	var v offer
	err := scanOffer(h.db.QueryRow(c, `SELECT `+offerColumns+` FROM fx_offers WHERE id=$1`, id), &v)
	if notFound(c, err) {
		return
	}
	ok(c, v)
}
func (h *Handler) updateOffer(c *gin.Context) {
	id, yes := pathID(c)
	if !yes {
		return
	}
	var in offerInput
	if !bind(c, &in) {
		return
	}
	if in.AttributionHours == 0 {
		in.AttributionHours = 720
	}
	tag, err := h.db.Exec(c, `UPDATE fx_offers SET advertiser_id=$2,name=$3,billing_type=$4,revenue_amount=$5::numeric,default_cost_amount=$6::numeric,currency=upper($7),daily_budget=$8::numeric,daily_click_cap=$9,daily_conversion_cap=$10,attribution_window_hours=$11,updated_at=now()WHERE id=$1`, id, in.AdvertiserID, strings.TrimSpace(in.Name), in.BillingType, in.Revenue, in.Cost, in.Currency, in.DailyBudget, in.DailyClickCap, in.DailyConversionCap, in.AttributionHours)
	if dbExec(c, tag, err) {
		return
	}
	h.log(c, "offer.update", "offer", id)
	h.getOffer(c)
}
func (h *Handler) offerStatus(c *gin.Context) {
	id, yes := pathID(c)
	if !yes {
		return
	}
	var in struct {
		Status string `json:"status" binding:"required,oneof=draft active paused expired"`
	}
	if !bind(c, &in) {
		return
	}
	if in.Status == "active" {
		var count int
		if err := h.db.QueryRow(c, `SELECT count(*) FROM fx_destinations WHERE offer_id=$1 AND status='active'`, id).Scan(&count); err != nil || count == 0 {
			c.JSON(http.StatusConflict, gin.H{"code": "NO_ACTIVE_DESTINATION"})
			return
		}
	}
	tag, err := h.db.Exec(c, `UPDATE fx_offers SET status=$2,updated_at=now()WHERE id=$1`, id, in.Status)
	if dbExec(c, tag, err) {
		return
	}
	h.log(c, "offer.status", "offer", id)
	h.getOffer(c)
}

type destination struct {
	ID           uuid.UUID      `json:"id"`
	OfferID      uuid.UUID      `json:"offer_id"`
	Name         string         `json:"name"`
	TargetURL    string         `json:"target_url"`
	Status       string         `json:"status"`
	Priority     int            `json:"priority"`
	Weight       int            `json:"weight"`
	GeoRules     map[string]any `json:"geo_rules"`
	DeviceRules  map[string]any `json:"device_rules"`
	LastHealthAt *time.Time     `json:"last_health_at"`
}
type destinationInput struct {
	Name        string         `json:"name" binding:"required,max=160"`
	TargetURL   string         `json:"target_url" binding:"required,max=2048"`
	Priority    int            `json:"priority"`
	Weight      int            `json:"weight" binding:"min=1,max=100000"`
	GeoRules    map[string]any `json:"geo_rules"`
	DeviceRules map[string]any `json:"device_rules"`
}

// normalizeRules treats omitted or null rule objects as "no restriction"; the columns are NOT NULL.
func (in *destinationInput) normalizeRules() {
	if in.GeoRules == nil {
		in.GeoRules = map[string]any{}
	}
	if in.DeviceRules == nil {
		in.DeviceRules = map[string]any{}
	}
}

func validateTarget(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	if host == "localhost" || strings.HasSuffix(host, ".local") {
		return false
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		return publicIP(ip)
	}
	return true
}
func publicIP(ip netip.Addr) bool {
	return ip.IsValid() && !ip.IsLoopback() && !ip.IsPrivate() && !ip.IsLinkLocalUnicast() && !ip.IsMulticast() && !ip.IsUnspecified()
}
func safeClient(ctx context.Context, raw string) (*http.Client, error) {
	u, err := url.Parse(raw)
	if err != nil || !validateTarget(raw) {
		return nil, net.InvalidAddrError("unsafe target")
	}
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", u.Hostname())
	if err != nil || len(ips) == 0 {
		return nil, net.InvalidAddrError("dns unavailable")
	}
	var selected netip.Addr
	for _, ip := range ips {
		if !publicIP(ip) {
			return nil, net.InvalidAddrError("private address")
		}
		if !selected.IsValid() {
			selected = ip
		}
	}
	port := u.Port()
	if port == "" {
		port = "443"
	}
	dialer := net.Dialer{Timeout: 2 * time.Second}
	transport := &http.Transport{Proxy: nil, DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
		return dialer.DialContext(ctx, network, net.JoinHostPort(selected.String(), port))
	}, TLSHandshakeTimeout: 2 * time.Second, DisableKeepAlives: true}
	return &http.Client{Timeout: 3 * time.Second, Transport: transport, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}, nil
}
func (h *Handler) createDestination(c *gin.Context) {
	offerID, yes := pathID(c)
	if !yes {
		return
	}
	var in destinationInput
	if !bind(c, &in) {
		return
	}
	in.normalizeRules()
	if !validateTarget(in.TargetURL) {
		c.JSON(http.StatusBadRequest, gin.H{"code": "INVALID_TARGET_URL"})
		return
	}
	if in.Priority == 0 {
		in.Priority = 100
	}
	if in.Weight == 0 {
		in.Weight = 100
	}
	var id uuid.UUID
	err := h.db.QueryRow(c, `INSERT INTO fx_destinations(offer_id,name,target_url,priority,weight,geo_rules,device_rules)VALUES($1,$2,$3,$4,$5,$6,$7)RETURNING id`, offerID, in.Name, in.TargetURL, in.Priority, in.Weight, in.GeoRules, in.DeviceRules).Scan(&id)
	if dbError(c, err) {
		return
	}
	h.log(c, "destination.create", "destination", id)
	c.Params[0].Value = id.String()
	h.getDestination(c)
}
func (h *Handler) listDestinations(c *gin.Context) {
	offerID, yes := pathID(c)
	if !yes {
		return
	}
	rows, err := h.db.Query(c, `SELECT id,offer_id,name,target_url,status,priority,weight,geo_rules,device_rules,last_health_at FROM fx_destinations WHERE offer_id=$1 ORDER BY priority,id`, offerID)
	if dbError(c, err) {
		return
	}
	defer rows.Close()
	items := []destination{}
	for rows.Next() {
		var v destination
		if rows.Scan(&v.ID, &v.OfferID, &v.Name, &v.TargetURL, &v.Status, &v.Priority, &v.Weight, &v.GeoRules, &v.DeviceRules, &v.LastHealthAt) == nil {
			items = append(items, v)
		}
	}
	ok(c, items)
}
func (h *Handler) getDestination(c *gin.Context) {
	id, yes := pathID(c)
	if !yes {
		return
	}
	var v destination
	err := h.db.QueryRow(c, `SELECT id,offer_id,name,target_url,status,priority,weight,geo_rules,device_rules,last_health_at FROM fx_destinations WHERE id=$1`, id).Scan(&v.ID, &v.OfferID, &v.Name, &v.TargetURL, &v.Status, &v.Priority, &v.Weight, &v.GeoRules, &v.DeviceRules, &v.LastHealthAt)
	if notFound(c, err) {
		return
	}
	ok(c, v)
}
func (h *Handler) updateDestination(c *gin.Context) {
	id, yes := pathID(c)
	if !yes {
		return
	}
	var in destinationInput
	if !bind(c, &in) {
		return
	}
	in.normalizeRules()
	if !validateTarget(in.TargetURL) {
		c.JSON(http.StatusBadRequest, gin.H{"code": "INVALID_TARGET_URL"})
		return
	}
	tag, err := h.db.Exec(c, `UPDATE fx_destinations SET name=$2,target_url=$3,priority=$4,weight=$5,geo_rules=$6,device_rules=$7,updated_at=now()WHERE id=$1`, id, in.Name, in.TargetURL, in.Priority, in.Weight, in.GeoRules, in.DeviceRules)
	if dbExec(c, tag, err) {
		return
	}
	h.log(c, "destination.update", "destination", id)
	h.getDestination(c)
}
func (h *Handler) healthDestination(c *gin.Context) {
	id, yes := pathID(c)
	if !yes {
		return
	}
	var target string
	if notFound(c, h.db.QueryRow(c, `SELECT target_url FROM fx_destinations WHERE id=$1`, id).Scan(&target)) {
		return
	}
	h.checkDestination(c, id, target)
	h.log(c, "destination.health_check", "destination", id)
	h.getDestination(c)
}
func (h *Handler) healthLoop(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			rows, err := h.db.Query(ctx, `SELECT id,target_url FROM fx_customer_links WHERE status IN('active','unhealthy') ORDER BY last_health_at NULLS FIRST LIMIT 500`)
			if err != nil {
				continue
			}
			for rows.Next() {
				var id uuid.UUID
				var target string
				if rows.Scan(&id, &target) == nil {
					note, iframeOK, healthy := probeTarget(ctx, target)
					status := "active"
					if !healthy {
						status = "unhealthy"
					}
					_, _ = h.db.Exec(ctx, `UPDATE fx_customer_links SET status=$2,iframe_allowed=$3,health_note=$4,last_health_at=now(),updated_at=now() WHERE id=$1 AND status IN('active','unhealthy')`, id, status, iframeOK, note)
				}
			}
			rows.Close()
		}
	}
}
func (h *Handler) checkDestination(ctx context.Context, id uuid.UUID, target string) {
	started := time.Now()
	status := "active"
	httpStatus := 0
	errorClass := ""
	client, clientErr := safeClient(ctx, target)
	req, _ := http.NewRequestWithContext(ctx, http.MethodHead, target, nil)
	var resp *http.Response
	var err error
	if clientErr == nil {
		resp, err = client.Do(req)
	} else {
		err = clientErr
	}
	if resp != nil {
		httpStatus = resp.StatusCode
		resp.Body.Close()
	}
	if err != nil || httpStatus >= 500 {
		status = "unhealthy"
		if err != nil {
			errorClass = "network"
		} else {
			errorClass = "server_error"
		}
	}
	_, _ = h.db.Exec(ctx, `WITH u AS(UPDATE fx_destinations SET status=$2,last_health_at=now(),updated_at=now()WHERE id=$1)INSERT INTO fx_destination_health_history(destination_id,status,http_status,latency_ms,error_class)VALUES($1,$2,$3,$4,NULLIF($5,''))`, id, status, httpStatus, time.Since(started).Milliseconds(), errorClass)
}

type domain struct {
	ID                   uuid.UUID  `json:"id"`
	Hostname             string     `json:"hostname"`
	Port                 int        `json:"port"`
	TLSEnabled           bool       `json:"tls_enabled"`
	Status               string     `json:"status"`
	CertificateExpiresAt *time.Time `json:"certificate_expires_at"`
	LastCheckedAt        *time.Time `json:"last_checked_at"`
}
type domainInput struct {
	Hostname   string `json:"hostname" binding:"required,hostname_rfc1123"`
	Port       int    `json:"port" binding:"required,min=1,max=65535"`
	TLSEnabled *bool  `json:"tls_enabled"`
}

func (h *Handler) createDomain(c *gin.Context) {
	var in domainInput
	if !bind(c, &in) {
		return
	}
	if !allowedDomainPort(in.Port) {
		c.JSON(400, gin.H{"code": "PORT_NOT_ALLOWED"})
		return
	}
	tls := true
	if in.TLSEnabled != nil {
		tls = *in.TLSEnabled
	}
	var v domain
	err := h.db.QueryRow(c, `INSERT INTO fx_domain_endpoints(hostname,port,tls_enabled)VALUES(lower($1),$2,$3)RETURNING id,hostname,port,tls_enabled,status,certificate_expires_at,last_checked_at`, in.Hostname, in.Port, tls).Scan(&v.ID, &v.Hostname, &v.Port, &v.TLSEnabled, &v.Status, &v.CertificateExpiresAt, &v.LastCheckedAt)
	if dbError(c, err) {
		return
	}
	h.log(c, "domain.create", "domain_endpoint", v.ID)
	created(c, v)
}
func (h *Handler) listDomains(c *gin.Context) {
	var total int64
	if dbError(c, h.db.QueryRow(c, `SELECT count(*) FROM fx_domain_endpoints`).Scan(&total)) {
		return
	}
	rows, err := h.db.Query(c, `SELECT id,hostname,port,tls_enabled,status,certificate_expires_at,last_checked_at FROM fx_domain_endpoints ORDER BY hostname,port,id LIMIT $1 OFFSET $2`, pageLimit(c), pageOffset(c))
	if dbError(c, err) {
		return
	}
	defer rows.Close()
	items := []domain{}
	for rows.Next() {
		var v domain
		if rows.Scan(&v.ID, &v.Hostname, &v.Port, &v.TLSEnabled, &v.Status, &v.CertificateExpiresAt, &v.LastCheckedAt) == nil {
			items = append(items, v)
		}
	}
	pagedOK(c, items, total)
}
func (h *Handler) updateDomain(c *gin.Context) {
	id, yes := pathID(c)
	if !yes {
		return
	}
	var in domainInput
	if !bind(c, &in) {
		return
	}
	if !allowedDomainPort(in.Port) {
		c.JSON(400, gin.H{"code": "PORT_NOT_ALLOWED"})
		return
	}
	tls := true
	if in.TLSEnabled != nil {
		tls = *in.TLSEnabled
	}
	tag, err := h.db.Exec(c, `UPDATE fx_domain_endpoints SET hostname=lower($2),port=$3,tls_enabled=$4,updated_at=now()WHERE id=$1`, id, in.Hostname, in.Port, tls)
	if dbExec(c, tag, err) {
		return
	}
	h.log(c, "domain.update", "domain_endpoint", id)
	ok(c, gin.H{"id": id})
}
func allowedDomainPort(port int) bool {
	raw := businessEnv("FLOWX_ALLOWED_PORTS", "80,443,8080,8443")
	for _, v := range strings.Split(raw, ",") {
		n, _ := strconv.Atoi(strings.TrimSpace(v))
		if n == port {
			return true
		}
	}
	return false
}

func (h *Handler) status(c *gin.Context, table, resource string) {
	id, yes := pathID(c)
	if !yes {
		return
	}
	var in struct {
		Status string `json:"status" binding:"required,oneof=active disabled"`
	}
	if !bind(c, &in) {
		return
	}
	query := `UPDATE ` + table + ` SET status=$2,updated_at=now()WHERE id=$1`
	tag, err := h.db.Exec(c, query, id, in.Status)
	if dbExec(c, tag, err) {
		return
	}
	h.log(c, resource+".status", resource, id)
	ok(c, gin.H{"id": id, "status": in.Status})
}
func (h *Handler) log(c *gin.Context, action, resource string, id uuid.UUID) {
	u := auth.CurrentUser(c)
	_ = h.audit.WriteAudit(c, &u.ID, action, resource, id.String())
}
func bind(c *gin.Context, v any) bool {
	if err := c.ShouldBindJSON(v); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": "INVALID_ARGUMENT", "message": err.Error()})
		return false
	}
	return true
}
func pathID(c *gin.Context) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": "INVALID_ID"})
		return uuid.Nil, false
	}
	return id, true
}
func nullableUUID(s string) any {
	if id, err := uuid.Parse(s); err == nil {
		return id
	}
	return nil
}
func pageLimit(c *gin.Context) int {
	v, _ := strconv.Atoi(c.DefaultQuery("page_size", c.DefaultQuery("limit", "50")))
	if v < 1 || v > 200 {
		return 50
	}
	return v
}
func pageNumber(c *gin.Context) int {
	v, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	if v < 1 || v > 10000 {
		return 1
	}
	return v
}
func pageOffset(c *gin.Context) int { return (pageNumber(c) - 1) * pageLimit(c) }
func pagedOK(c *gin.Context, items any, total int64) {
	// Keep option-list callers compatible until every screen opts into pagination.
	if c.Query("page") == "" {
		ok(c, items)
		return
	}
	ok(c, gin.H{"items": items, "page": pageNumber(c), "page_size": pageLimit(c), "total": total})
}
func dbError(c *gin.Context, err error) bool {
	if err != nil {
		slog.Warn("database operation failed", "error", err, "request_id", c.GetString("request_id"))
		c.JSON(http.StatusConflict, gin.H{"code": "DATABASE_CONSTRAINT"})
		return true
	}
	return false
}
func notFound(c *gin.Context, err error) bool {
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"code": "NOT_FOUND"})
		return true
	}
	return false
}
func dbExec(c *gin.Context, tag interface{ RowsAffected() int64 }, err error) bool {
	if dbError(c, err) {
		return true
	}
	if tag.RowsAffected() == 0 {
		c.JSON(http.StatusNotFound, gin.H{"code": "NOT_FOUND"})
		return true
	}
	return false
}
func ok(c *gin.Context, data any)      { c.JSON(http.StatusOK, gin.H{"code": "OK", "data": data}) }
func created(c *gin.Context, data any) { c.JSON(http.StatusCreated, gin.H{"code": "OK", "data": data}) }
