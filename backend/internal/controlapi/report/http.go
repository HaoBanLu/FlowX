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
	offer, link := c.Query("offer_id"), c.Query("link_id")
	from = from.Truncate(time.Hour)
	to = to.Truncate(time.Hour).Add(time.Hour)
	points := map[time.Time]*trendPoint{}
	for at := from; at.Before(to); at = at.Add(time.Hour) {
		points[at] = &trendPoint{Bucket: at, Revenue: "0", Cost: "0", Profit: "0"}
	}
	rows, err := h.ch.Query(ctx, `SELECT toStartOfHour(event_time),count(),uniqExact(anonymous_subject_id),toString(sum(revenue)),toString(sum(cost)) FROM click_events WHERE event_time>=? AND event_time<? AND (?='' OR channel_id=toUUIDOrZero(?))AND(?='' OR offer_id=toUUIDOrZero(?))AND(?='' OR link_id=toUUIDOrZero(?)) GROUP BY 1 ORDER BY 1`, from, to, scope, scope, offer, offer, link, link)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var bucket time.Time
		var clicks, visitors uint64
		var revenue, cost string
		if rows.Scan(&bucket, &clicks, &visitors, &revenue, &cost) == nil {
			bucket = bucket.UTC()
			if p := points[bucket]; p != nil {
				p.Clicks, p.UniqueVisitors, p.Revenue, p.Cost = clicks, visitors, revenue, cost
			}
		}
	}
	rows.Close()
	pgRows, err := h.pg.Query(ctx, `SELECT date_trunc('hour',occurred_at),count(*),COALESCE(sum(amount),0)::text,COALESCE(sum(payout),0)::text FROM fx_conversions WHERE occurred_at>=$1 AND occurred_at<$2 AND($3='' OR channel_id=$3::uuid)AND($4='' OR offer_id=$4::uuid)AND($5='' OR link_id=$5::uuid)AND status='approved' GROUP BY 1`, from, to, scope, offer, link)
	if err == nil {
		for pgRows.Next() {
			var bucket time.Time
			var conversions int64
			var revenue, cost string
			if pgRows.Scan(&bucket, &conversions, &revenue, &cost) == nil {
				if p := points[bucket.UTC()]; p != nil {
					p.Conversions = conversions
					p.Revenue = addDecimalStrings(p.Revenue, revenue)
					p.Cost = addDecimalStrings(p.Cost, cost)
				}
			}
		}
		pgRows.Close()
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
	offer, link := c.Query("offer_id"), c.Query("link_id")
	var clicks, uv, risky uint64
	var revenue, cost string
	err := h.ch.QueryRow(ctx, `SELECT count(),uniqExact(anonymous_subject_id),toString(sum(revenue)),toString(sum(cost)),countIf(risk_score>=70) FROM click_events WHERE event_time>=? AND event_time<? AND (?='' OR channel_id=toUUIDOrZero(?)) AND (?='' OR offer_id=toUUIDOrZero(?)) AND (?='' OR link_id=toUUIDOrZero(?))`, from, to, scope, scope, offer, offer, link, link).Scan(&clicks, &uv, &revenue, &cost, &risky)
	if err != nil {
		return nil, err
	}
	var conversions int64
	var conversionRevenue, conversionCost string
	_ = h.pg.QueryRow(ctx, `SELECT count(*),COALESCE(sum(amount),0)::text,COALESCE(sum(payout),0)::text FROM fx_conversions WHERE occurred_at>=$1 AND occurred_at<$2 AND($3='' OR channel_id=$3::uuid)AND($4='' OR offer_id=$4::uuid)AND status='approved'`, from, to, scope, offer).Scan(&conversions, &conversionRevenue, &conversionCost)
	r, _ := decimal.NewFromString(revenue)
	cr, _ := decimal.NewFromString(conversionRevenue)
	co, _ := decimal.NewFromString(cost)
	cc, _ := decimal.NewFromString(conversionCost)
	revenue = r.Add(cr).String()
	cost = co.Add(cc).String()
	profit, epc, cvr, roi := financialMetrics(revenue, cost, clicks, conversions)
	return gin.H{"clicks": clicks, "unique_visitors": uv, "conversions": conversions, "revenue": revenue, "cost": cost, "profit": profit, "epc": epc, "cvr": cvr, "roi": roi, "risk_clicks": risky, "from": from, "to": to}, nil
}
func (h *Handler) clicks(c *gin.Context) {
	scope, yes := h.scope(c)
	if !yes {
		return
	}
	from, to := rangeTime(c)
	offer, link, dest, country, device, sub1 := c.Query("offer_id"), c.Query("link_id"), c.Query("destination_id"), c.Query("country"), c.Query("device"), c.Query("sub1")
	clickID := c.Query("click_id")
	minRisk, _ := strconv.Atoi(c.DefaultQuery("min_risk", "0"))
	if minRisk < 0 || minRisk > 100 {
		minRisk = 0
	}
	where := ` FROM click_events WHERE event_time>=? AND event_time<? AND (?='' OR channel_id=toUUIDOrZero(?)) AND (?='' OR offer_id=toUUIDOrZero(?)) AND (?='' OR link_id=toUUIDOrZero(?)) AND (?='' OR destination_id=toUUIDOrZero(?)) AND (?='' OR country=?) AND (?='' OR device_type=?) AND (?='' OR sub1=?) AND (?='' OR click_id=toUUIDOrZero(?)) AND risk_score>=?`
	args := []any{from, to, scope, scope, offer, offer, link, link, dest, dest, country, country, device, device, sub1, sub1, clickID, clickID, minRisk}
	var total uint64
	if err := h.ch.QueryRow(c, `SELECT count()`+where, args...).Scan(&total); err != nil {
		c.JSON(500, gin.H{"code": "ANALYTICS_ERROR"})
		return
	}
	page, size := reportPage(c)
	rows, err := h.ch.Query(c, `SELECT event_time,click_id,channel_id,offer_id,link_id,destination_id,anonymous_subject_id,country,device_type,os,browser,referer_domain,sub1,risk_score,toString(revenue),toString(cost),redirect_status,latency_ms`+where+` ORDER BY event_time DESC LIMIT ? OFFSET ?`, append(args, size, (page-1)*size)...)
	if err != nil {
		slog.Error("click list query failed", "error", err)
		c.JSON(500, gin.H{"code": "ANALYTICS_ERROR"})
		return
	}
	defer rows.Close()
	items := []gin.H{}
	for rows.Next() {
		var at time.Time
		var click, channel, offer, link, dest uuid.UUID
		var subject, country, device, osv, browser, referer, sub, revenue, cost string
		var risk uint8
		var status uint16
		var latency uint32
		if rows.Scan(&at, &click, &channel, &offer, &link, &dest, &subject, &country, &device, &osv, &browser, &referer, &sub, &risk, &revenue, &cost, &status, &latency) == nil {
			items = append(items, gin.H{"occurred_at": at, "click_id": click, "channel_id": channel, "offer_id": offer, "link_id": link, "destination_id": dest, "subject_id": subject, "country": country, "device": device, "os": osv, "browser": browser, "referer": referer, "sub1": sub, "risk_score": risk, "revenue": revenue, "cost": cost, "status": status, "latency_ms": latency})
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
	var channel, offer, link, dest uuid.UUID
	var subject string
	if h.ch.QueryRow(c, `SELECT event_time,channel_id,offer_id,link_id,destination_id,anonymous_subject_id FROM click_attribution_index WHERE click_id=? AND(?='' OR channel_id=toUUIDOrZero(?))ORDER BY event_time DESC LIMIT 1`, click, scope, scope).Scan(&at, &channel, &offer, &link, &dest, &subject) != nil {
		c.JSON(404, gin.H{"code": "NOT_FOUND"})
		return
	}
	rows, _ := h.pg.Query(c, `SELECT id,status,advertiser_order_id,event_type,amount::text,payout::text,occurred_at FROM fx_conversions WHERE click_id=$1 ORDER BY occurred_at`, click)
	defer rows.Close()
	conversions := []gin.H{}
	for rows.Next() {
		var id uuid.UUID
		var status, order, event, amount, payout string
		var occurred time.Time
		if rows.Scan(&id, &status, &order, &event, &amount, &payout, &occurred) == nil {
			conversions = append(conversions, gin.H{"id": id, "status": status, "order_id": order, "event_type": event, "amount": amount, "payout": payout, "occurred_at": occurred})
		}
	}
	c.JSON(200, gin.H{"code": "OK", "data": gin.H{"click": gin.H{"click_id": click, "occurred_at": at, "channel_id": channel, "offer_id": offer, "link_id": link, "destination_id": dest, "subject_id": subject}, "conversions": conversions}})
}
