package report

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"time"

	"flowx/backend/internal/controlapi/auth"
	"flowx/backend/pkg/platform/analyticsdb"
	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
)

// summaryCacheTTL stays well below the 30-second report visibility target.
const summaryCacheTTL = 15 * time.Second

type Handler struct {
	ch     clickhouse.Conn
	pg     *pgxpool.Pool
	cancel context.CancelFunc
	cache  *resultCache
}

func New(pg *pgxpool.Pool) (*Handler, error) {
	ch, err := analyticsdb.Open(context.Background(), os.Getenv("FLOWX_CLICKHOUSE_DSN"))
	if err != nil {
		slog.Error("report analytics connection failed", "error", err)
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	h := &Handler{ch: ch, pg: pg, cancel: cancel, cache: newResultCache(summaryCacheTTL)}
	go h.exportLoop(ctx)
	return h, nil
}
func (h *Handler) Close() { h.cancel(); _ = h.ch.Close() }
func (h *Handler) Register(r *gin.RouterGroup) {
	r.GET("/reports/overview", h.overview)
	r.GET("/reports/trends", h.trends)
	r.GET("/reports/clicks", h.clicks)
	r.GET("/trace/:click_id", h.trace)
	h.registerExportRoutes(r)
}

type trendPoint struct {
	Bucket         time.Time `json:"bucket"`
	Clicks         uint64    `json:"clicks"`
	UniqueVisitors uint64    `json:"unique_visitors"`
	Conversions    int64     `json:"conversions"`
	Revenue        string    `json:"revenue"`
	Cost           string    `json:"cost"`
	Profit         string    `json:"profit"`
}

// cachedSummary shares one query per user scope and filter set; the shared load must not die with the first caller's request.
func (h *Handler) cachedSummary(c *gin.Context, kind, scope string, load func(context.Context) (any, error)) {
	data, err := h.cache.get(kind+"|"+scope+"|"+c.Request.URL.RawQuery, func() (any, error) {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(c.Request.Context()), 30*time.Second)
		defer cancel()
		return load(ctx)
	})
	if err != nil {
		slog.Error("report summary query failed", "kind", kind, "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"code": "ANALYTICS_ERROR"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"code": "OK", "data": data})
}

func (h *Handler) trends(c *gin.Context) {
	scope, yes := h.scope(c)
	if !yes {
		return
	}
	h.cachedSummary(c, "trends", scope, func(ctx context.Context) (any, error) { return h.loadTrends(ctx, c, scope) })
}

func (h *Handler) loadTrends(ctx context.Context, c *gin.Context, scope string) ([]trendPoint, error) {
	from, to := rangeTime(c)
	customer, link := c.Query("customer_id"), c.Query("link_id")
	from = from.Truncate(time.Hour)
	to = to.Truncate(time.Hour).Add(time.Hour)
	points := map[time.Time]*trendPoint{}
	for at := from; at.Before(to); at = at.Add(time.Hour) {
		points[at] = &trendPoint{Bucket: at, Revenue: "0", Cost: "0", Profit: "0"}
	}
	rows, err := h.ch.Query(ctx, `SELECT toStartOfHour(event_time),countIf(visit_kind='relay'),uniqExact(anonymous_subject_id),toString(sum(revenue)),toString(sum(cost)) FROM visit_events WHERE event_time>=? AND event_time<? AND (?='' OR channel_id=toUUIDOrZero(?))AND(?='' OR customer_id=toUUIDOrZero(?))AND(?='' OR link_id=toUUIDOrZero(?)) GROUP BY 1 ORDER BY 1`, from, to, scope, scope, customer, customer, link, link)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	hidePrice := auth.CurrentUser(c).RoleCode == "channel"
	for rows.Next() {
		var bucket time.Time
		var clicks, visitors uint64
		var revenue, cost string
		if rows.Scan(&bucket, &clicks, &visitors, &revenue, &cost) == nil {
			bucket = bucket.UTC()
			if p := points[bucket]; p != nil {
				p.Clicks, p.UniqueVisitors, p.Cost = clicks, visitors, cost
				if hidePrice {
					p.Revenue = "0"
				} else {
					p.Revenue = revenue
				}
			}
		}
	}
	result := make([]trendPoint, 0, len(points))
	for at := from; at.Before(to); at = at.Add(time.Hour) {
		p := points[at]
		r, _ := decimal.NewFromString(p.Revenue)
		co, _ := decimal.NewFromString(p.Cost)
		p.Profit = r.Sub(co).String()
		result = append(result, *p)
	}
	return result, nil
}

func addDecimalStrings(left, right string) string {
	a, _ := decimal.NewFromString(left)
	b, _ := decimal.NewFromString(right)
	return a.Add(b).String()
}
func (h *Handler) scope(c *gin.Context) (string, bool) {
	u := auth.CurrentUser(c)
	if u.RoleCode != "channel" {
		return "", true
	}
	var id string
	if h.pg.QueryRow(c, `SELECT id FROM fx_channels WHERE login_user_id=$1`, u.ID).Scan(&id) != nil {
		c.JSON(http.StatusForbidden, gin.H{"code": "CHANNEL_SCOPE_MISSING"})
		return "", false
	}
	return id, true
}
func rangeTime(c *gin.Context) (time.Time, time.Time) {
	to := time.Now().UTC()
	from := to.Add(-24 * time.Hour)
	switch c.Query("range") {
	case "7d":
		from = to.Add(-7 * 24 * time.Hour)
	case "30d":
		from = to.Add(-30 * 24 * time.Hour)
	}
	if x, e := time.Parse(time.RFC3339, c.Query("from")); e == nil {
		from = x
	}
	if x, e := time.Parse(time.RFC3339, c.Query("to")); e == nil {
		to = x
	}
	if to.Sub(from) > 31*24*time.Hour {
		from = to.Add(-31 * 24 * time.Hour)
	}
	return from, to
}
func (h *Handler) overview(c *gin.Context) {
	scope, yes := h.scope(c)
	if !yes {
		return
	}
	h.cachedSummary(c, "overview", scope, func(ctx context.Context) (any, error) { return h.loadOverview(ctx, c, scope) })
}

func (h *Handler) loadOverview(ctx context.Context, c *gin.Context, scope string) (gin.H, error) {
	from, to := rangeTime(c)
	customer, link := c.Query("customer_id"), c.Query("link_id")
	var pv, uv, ips, billed, retain, overflow, risky uint64
	var revenue, cost string
	err := h.ch.QueryRow(ctx, `SELECT countIf(visit_kind='relay'),uniqExact(anonymous_subject_id),uniqExact(ip_hash),countIf(billed_ip=1),countIf(visit_kind='retain'),countIf(overflow=1),toString(sumIf(revenue,visit_kind='relay')),toString(sumIf(cost,visit_kind='relay')),countIf(risk_score>=70) FROM visit_events WHERE event_time>=? AND event_time<? AND (?='' OR channel_id=toUUIDOrZero(?)) AND (?='' OR customer_id=toUUIDOrZero(?)) AND (?='' OR link_id=toUUIDOrZero(?))`, from, to, scope, scope, customer, customer, link, link).Scan(&pv, &uv, &ips, &billed, &retain, &overflow, &revenue, &cost, &risky)
	if err != nil {
		return nil, err
	}
	if auth.CurrentUser(c).RoleCode == "channel" {
		revenue = "0"
	}
	profit, epc, _, roi := financialMetrics(revenue, cost, pv, 0)
	return gin.H{"clicks": pv, "pv": pv, "unique_visitors": uv, "unique_ips": ips, "billed_ips": billed, "retain_visits": retain, "overflow": overflow, "conversions": 0, "revenue": revenue, "cost": cost, "profit": profit, "epc": epc, "cvr": "0", "roi": roi, "risk_clicks": risky, "from": from, "to": to}, nil
}
func (h *Handler) clicks(c *gin.Context) {
	scope, yes := h.scope(c)
	if !yes {
		return
	}
	from, to := rangeTime(c)
	customer, link, device, kind := c.Query("customer_id"), c.Query("link_id"), c.Query("device"), c.Query("visit_kind")
	channelFilter := c.Query("channel_id")
	if u := auth.CurrentUser(c); u.RoleCode == "channel" {
		channelFilter = ""
	}
	visitID := c.Query("click_id")
	if visitID == "" {
		visitID = c.Query("visit_id")
	}
	minRisk, _ := strconv.Atoi(c.DefaultQuery("min_risk", "0"))
	if minRisk < 0 || minRisk > 100 {
		minRisk = 0
	}
	overflowOnly := c.Query("overflow") == "1"
	where := ` FROM visit_events WHERE event_time>=? AND event_time<? AND (?='' OR channel_id=toUUIDOrZero(?)) AND (?='' OR customer_id=toUUIDOrZero(?)) AND (?='' OR link_id=toUUIDOrZero(?)) AND (?='' OR device_type=?) AND (?='' OR visit_kind=?) AND (?='' OR visit_id=toUUIDOrZero(?)) AND risk_score>=?`
	args := []any{from, to, scope, scope, customer, customer, link, link, device, device, kind, kind, visitID, visitID, minRisk}
	if overflowOnly {
		where += ` AND overflow=1`
	}
	where += ` AND (?='' OR channel_id=toUUIDOrZero(?))`
	args = append(args, channelFilter, channelFilter)
	var total uint64
	if err := h.ch.QueryRow(c, `SELECT count()`+where, args...).Scan(&total); err != nil {
		c.JSON(500, gin.H{"code": "ANALYTICS_ERROR"})
		return
	}
	page, size := reportPage(c)
	rows, err := h.ch.Query(c, `SELECT event_time,visit_id,channel_id,customer_id,link_id,customer_link_id,anonymous_subject_id,device_type,os,browser,referer_domain,host,path,open_mode,visit_kind,ip_seq,overflow,billed_ip,risk_score,toString(revenue),toString(cost),latency_ms`+where+` ORDER BY event_time DESC LIMIT ? OFFSET ?`, append(args, size, (page-1)*size)...)
	if err != nil {
		slog.Error("visit list query failed", "error", err)
		c.JSON(500, gin.H{"code": "ANALYTICS_ERROR"})
		return
	}
	defer rows.Close()
	hidePrice := auth.CurrentUser(c).RoleCode == "channel"
	items := []gin.H{}
	for rows.Next() {
		var at time.Time
		var visit, channel, customerID, linkID, product uuid.UUID
		var subject, deviceName, osv, browser, referer, host, path, mode, visitKind, revenue, cost string
		var seq uint16
		var overflow, billed, risk uint8
		var latency uint32
		if rows.Scan(&at, &visit, &channel, &customerID, &linkID, &product, &subject, &deviceName, &osv, &browser, &referer, &host, &path, &mode, &visitKind, &seq, &overflow, &billed, &risk, &revenue, &cost, &latency) == nil {
			if hidePrice {
				revenue = "0"
			}
			items = append(items, gin.H{"occurred_at": at, "click_id": visit, "visit_id": visit, "channel_id": channel, "customer_id": customerID, "link_id": linkID, "customer_link_id": product, "subject_id": subject, "device": deviceName, "os": osv, "browser": browser, "referer": referer, "host": host, "path": path, "open_mode": mode, "visit_kind": visitKind, "ip_seq": seq, "overflow": overflow == 1, "billed_ip": billed == 1, "risk_score": risk, "revenue": revenue, "cost": cost, "latency_ms": latency})
		}
	}
	c.JSON(200, gin.H{"code": "OK", "data": gin.H{"items": items, "page": page, "page_size": size, "total": total}})
}
func reportPage(c *gin.Context) (int, int) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	if page < 1 || page > 500 {
		page = 1
	}
	size, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	if size < 1 || size > 200 {
		size = 20
	}
	return page, size
}
func (h *Handler) trace(c *gin.Context) {
	scope, yes := h.scope(c)
	if !yes {
		return
	}
	click, err := uuid.Parse(c.Param("click_id"))
	if err != nil {
		c.JSON(400, gin.H{"code": "INVALID_ID"})
		return
	}
	var at time.Time
	var channel, customer, link, product uuid.UUID
	var subject, host, path, mode, kind string
	if h.ch.QueryRow(c, `SELECT event_time,channel_id,customer_id,link_id,customer_link_id,anonymous_subject_id,host,path,open_mode,visit_kind FROM visit_events WHERE visit_id=? AND(?='' OR channel_id=toUUIDOrZero(?))ORDER BY event_time DESC LIMIT 1`, click, scope, scope).Scan(&at, &channel, &customer, &link, &product, &subject, &host, &path, &mode, &kind) != nil {
		c.JSON(404, gin.H{"code": "NOT_FOUND"})
		return
	}
	c.JSON(200, gin.H{"code": "OK", "data": gin.H{"click": gin.H{"click_id": click, "visit_id": click, "occurred_at": at, "channel_id": channel, "customer_id": customer, "link_id": link, "customer_link_id": product, "subject_id": subject, "host": host, "path": path, "open_mode": mode, "visit_kind": kind}, "conversions": []gin.H{}}})
}
