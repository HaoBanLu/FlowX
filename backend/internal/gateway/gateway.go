package gateway

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"flowx/backend/internal/routing"
	"flowx/backend/pkg/events"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"github.com/shopspring/decimal"
	"github.com/twmb/franz-go/pkg/kgo"
)

type Link struct {
	ID, Code, HostPort, ChannelID, OfferID, DestinationID, TargetURL, FallbackURL, Revenue, Cost, Payout string
	RuleSetID                                                                                            string
	ConfigVersion                                                                                        int
	Allowed                                                                                              map[string]bool
	ExpiresAt                                                                                            *time.Time
	Rule                                                                                                 *routing.RuleSet
	DestinationMeta                                                                                      map[string]destinationMeta
	DailyClickCap, DailyConversionCap, DailyBudgetMicros, ChargeMicros                                   int64
}
type destinationMeta struct {
	OfferID, URL, Revenue, Cost, Payout                                string
	DailyClickCap, DailyConversionCap, DailyBudgetMicros, ChargeMicros int64
}
type Service struct {
	db        *pgxpool.Pool
	redis     *redis.Client
	kafka     *kgo.Client
	salt      []byte
	mu        sync.RWMutex
	links     map[string]Link
	riskBlack map[string]bool
	riskWhite map[string]bool
}

func New(ctx context.Context) (*Service, error) {
	dsn := os.Getenv("FLOWX_POSTGRES_DSN")
	if dsn == "" {
		return nil, errors.New("FLOWX_POSTGRES_DSN required")
	}
	db, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, err
	}
	raddr := env("FLOWX_VALKEY_ADDR", "valkey:6379")
	rdb := redis.NewClient(&redis.Options{Addr: raddr, PoolSize: 100, MinIdleConns: 5})
	if err = rdb.Ping(ctx).Err(); err != nil {
		return nil, err
	}
	k, err := kgo.NewClient(kgo.SeedBrokers(env("FLOWX_KAFKA_BROKERS", "kafka:9092")))
	if err != nil {
		return nil, err
	}
	s := &Service{db: db, redis: rdb, kafka: k, salt: []byte(env("FLOWX_PRIVACY_SALT", "development-only-change-me")), links: map[string]Link{}, riskBlack: map[string]bool{}, riskWhite: map[string]bool{}}
	if err = s.Refresh(ctx); err != nil {
		return nil, err
	}
	go s.refreshLoop(ctx)
	return s, nil
}
func (s *Service) Close() { s.kafka.Close(); _ = s.redis.Close(); s.db.Close() }
func (s *Service) refreshLoop(ctx context.Context) {
	t := time.NewTicker(5 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			_ = s.Refresh(ctx)
		}
	}
}
func (s *Service) Refresh(ctx context.Context) error {
	rows, err := s.db.Query(ctx, `SELECT l.id,l.short_code,de.hostname||CASE WHEN(de.tls_enabled AND de.port=443)OR(NOT de.tls_enabled AND de.port=80)THEN '' ELSE ':'||de.port::text END,l.channel_id,l.offer_id,d.id,d.target_url,COALESCE(l.fallback_url,''),o.revenue_amount::text,o.default_cost_amount::text,l.config_version,l.allowed_params,l.expires_at,COALESCE(o.daily_click_cap,0),COALESCE(o.daily_conversion_cap,0),COALESCE(o.daily_budget::text,'0'),o.billing_type FROM fx_tracking_links l JOIN fx_domain_endpoints de ON de.id=l.domain_endpoint_id AND de.status='active' JOIN fx_offers o ON o.id=l.offer_id AND o.status='active' JOIN LATERAL(SELECT * FROM fx_destinations x WHERE x.offer_id=o.id AND x.status='active' ORDER BY priority,id LIMIT 1)d ON true WHERE l.status='active' AND l.link_type='tracking'`)
	if err != nil {
		return err
	}
	next := map[string]Link{}
	for rows.Next() {
		var x Link
		var allowed []string
		var budget, billing string
		if err = rows.Scan(&x.ID, &x.Code, &x.HostPort, &x.ChannelID, &x.OfferID, &x.DestinationID, &x.TargetURL, &x.FallbackURL, &x.Revenue, &x.Cost, &x.ConfigVersion, &allowed, &x.ExpiresAt, &x.DailyClickCap, &x.DailyConversionCap, &budget, &billing); err != nil {
			return err
		}
		x.DailyBudgetMicros = micros(budget)
		x.Payout = x.Cost
		if billing == "cpc" {
			x.ChargeMicros = micros(x.Revenue)
		} else {
			x.Revenue, x.Cost = "0", "0"
		}
		x.Allowed = map[string]bool{}
		for _, p := range allowed {
			x.Allowed[p] = true
		}
		next[strings.ToLower(x.HostPort)+"/"+x.Code] = x
	}
	if err = rows.Err(); err != nil {
		return err
	}
	rows.Close()
	meta := map[string]destinationMeta{}
	rows, err = s.db.Query(ctx, `SELECT d.id,d.offer_id,d.target_url,o.revenue_amount::text,o.default_cost_amount::text,COALESCE(o.daily_click_cap,0),COALESCE(o.daily_conversion_cap,0),COALESCE(o.daily_budget::text,'0'),o.billing_type FROM fx_destinations d JOIN fx_offers o ON o.id=d.offer_id WHERE d.status='active' AND o.status='active'`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var id string
		var m destinationMeta
		var budget, billing string
		if err = rows.Scan(&id, &m.OfferID, &m.URL, &m.Revenue, &m.Cost, &m.DailyClickCap, &m.DailyConversionCap, &budget, &billing); err != nil {
			return err
		}
		m.DailyBudgetMicros = micros(budget)
		m.Payout = m.Cost
		if billing == "cpc" {
			m.ChargeMicros = micros(m.Revenue)
		} else {
			m.Revenue, m.Cost = "0", "0"
		}
		meta[id] = m
	}
	rows.Close()
	rows, err = s.db.Query(ctx, `SELECT l.id,l.short_code,de.hostname||CASE WHEN(de.tls_enabled AND de.port=443)OR(NOT de.tls_enabled AND de.port=80)THEN '' ELSE ':'||de.port::text END,l.channel_id,l.rule_set_id,v.config,COALESCE(l.fallback_url,''),l.config_version,l.allowed_params,l.expires_at FROM fx_tracking_links l JOIN fx_domain_endpoints de ON de.id=l.domain_endpoint_id AND de.status='active' JOIN fx_rule_sets r ON r.id=l.rule_set_id AND r.status='active' JOIN fx_rule_set_versions v ON v.rule_set_id=r.id AND v.version=r.published_version WHERE l.status='active' AND l.link_type='smart'`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var x Link
		var raw []byte
		var allowed []string
		if err = rows.Scan(&x.ID, &x.Code, &x.HostPort, &x.ChannelID, &x.RuleSetID, &raw, &x.FallbackURL, &x.ConfigVersion, &allowed, &x.ExpiresAt); err != nil {
			return err
		}
		var rule routing.RuleSet
		if json.Unmarshal(raw, &rule) != nil || routing.Validate(rule) != nil {
			continue
		}
		x.Rule = &rule
		x.DestinationMeta = meta
		x.Allowed = map[string]bool{}
		for _, p := range allowed {
			x.Allowed[p] = true
		}
		next[strings.ToLower(x.HostPort)+"/"+x.Code] = x
	}
	black, white := map[string]bool{}, map[string]bool{}
	riskRows, riskErr := s.db.Query(ctx, `SELECT list_type,subject_type,encode(subject_value_hash,'hex'),scope_type,COALESCE(scope_id::text,'') FROM fx_risk_lists WHERE expires_at IS NULL OR expires_at>now()`)
	if riskErr == nil {
		for riskRows.Next() {
			var listType, subjectType, hash, scopeType, scopeID string
			if riskRows.Scan(&listType, &subjectType, &hash, &scopeType, &scopeID) == nil {
				key := subjectType + ":" + scopeType + ":" + scopeID + ":" + hash
				if listType == "white" {
					white[key] = true
				} else {
					black[key] = true
				}
			}
		}
		riskRows.Close()
	}
	s.mu.Lock()
	s.links = next
	s.riskBlack, s.riskWhite = black, white
	s.mu.Unlock()
	return nil
}
func (s *Service) Register(r *gin.Engine) {
	r.GET("/r/:short_code", s.redirect)
	r.GET("/trafficback", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(`<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>暂无可用内容</title></head><body style="font-family:system-ui;text-align:center;padding:15vh 1rem;color:#444"><h1>暂无可用内容</h1><p>请稍后再试。</p></body></html>`))
	})
}
func (s *Service) redirect(c *gin.Context) {
	start := time.Now()
	s.mu.RLock()
	link, ok := s.links[strings.ToLower(c.Request.Host)+"/"+c.Param("short_code")]
	if !ok {
		link, ok = s.links["localhost/"+c.Param("short_code")]
	}
	s.mu.RUnlock()
	if !ok || (link.ExpiresAt != nil && link.ExpiresAt.Before(start)) {
		c.JSON(http.StatusNotFound, gin.H{"code": "LINK_NOT_FOUND"})
		return
	}
	ip := clientIP(c)
	if s.riskBlocked("ip", ip, link) {
		c.JSON(http.StatusForbidden, gin.H{"code": "TRAFFIC_REJECTED", "reason": "ip_blacklist"})
		return
	}
	requestID := c.GetString("request_id")
	if requestID == "" {
		requestID = uuid.Must(uuid.NewV7()).String()
	}
	clickID := uuid.Must(uuid.NewV7()).String()
	subject := cookieOrHash(c, "fx_subject", ip+"|"+c.GetHeader("User-Agent"), s.salt, 365*24*time.Hour)
	if s.riskBlocked("subject", subject, link) || s.riskBlocked("channel", link.ChannelID, link) || s.riskBlocked("offer", link.OfferID, link) {
		c.JSON(http.StatusForbidden, gin.H{"code": "TRAFFIC_REJECTED", "reason": "risk_list"})
		return
	}
	session := cookieOrHash(c, "fx_session", subject+"|"+start.UTC().Format("2006-01-02T15"), s.salt, 30*time.Minute)
	device, operatingSystem, browser := classifyUA(c.GetHeader("User-Agent"))
	selector := "tracking"
	fallbackReason := ""
	excluded := []string{}
	candidates := []string{}
	if link.Rule != nil {
		sequence, _ := s.redis.Incr(c, "fx:rr:"+link.ID).Uint64()
		decision := routing.Evaluate(*link.Rule, routing.Context{Device: device, OS: operatingSystem, Browser: browser, Referer: refererHost(c), SubjectID: subject, Now: start}, sequence)
		selector = "smart"
		excluded = decision.Rejected
		candidates = decision.Candidates
		if decision.Destination == nil {
			if safeFallback(decision.FallbackURL, c.Query("flowx_tb")) {
				link.TargetURL = decision.FallbackURL
				fallbackReason = "no_eligible_destination"
			} else {
				c.Redirect(http.StatusFound, "/trafficback")
				return
			}
		} else if m, found := link.DestinationMeta[decision.Destination.ID]; found {
			link.DestinationID = decision.Destination.ID
			link.OfferID = m.OfferID
			link.TargetURL = m.URL
			link.Revenue = m.Revenue
			link.Cost = m.Cost
			link.Payout = m.Payout
			link.DailyClickCap = m.DailyClickCap
			link.DailyConversionCap = m.DailyConversionCap
			link.DailyBudgetMicros = m.DailyBudgetMicros
			link.ChargeMicros = m.ChargeMicros
		} else {
			c.Redirect(http.StatusFound, "/trafficback")
			return
		}
	}
	if link.OfferID == "" {
		link.OfferID = uuid.Nil.String()
	}
	if link.DestinationID == "" {
		link.DestinationID = uuid.Nil.String()
	}
	if s.riskBlocked("offer", link.OfferID, link) {
		c.JSON(http.StatusForbidden, gin.H{"code": "TRAFFIC_REJECTED", "reason": "offer_blacklist"})
		return
	}
	day := start.UTC().Format("20060102")
	freqKey := "fx:freq:subject:" + subject + ":" + day
	allowed, visits := s.quotaAndVisits(c, link, "fx:quota:"+link.OfferID+":"+day, freqKey)
	if !allowed {
		if safeFallback(link.FallbackURL, c.Query("flowx_tb")) {
			u, _ := url.Parse(link.FallbackURL)
			q := u.Query()
			q.Set("flowx_tb", "1")
			u.RawQuery = q.Encode()
			c.Redirect(http.StatusFound, u.String())
		} else {
			c.Redirect(http.StatusFound, "/trafficback")
		}
		return
	}
	target, _ := url.Parse(link.TargetURL)
	q := target.Query()
	q.Set("click_id", clickID)
	for k, vs := range c.Request.URL.Query() {
		if link.Allowed[k] && len(vs) > 0 {
			q.Set(k, vs[0])
		}
	}
	target.RawQuery = q.Encode()
	iphash := digest(s.salt, ip)
	risk, riskReasons := riskAssessment(c, ip)
	if visits >= 20 {
		risk = min(uint8(100), risk+25)
		riskReasons = append(riskReasons, "high_subject_frequency")
	}
	ev := events.TrafficDecision{SchemaVersion: 1, EventID: uuid.NewString(), EventType: "traffic.decision", OccurredAt: start.UTC(), ReceivedAt: time.Now().UTC(), RequestID: requestID, ClickID: clickID, LinkID: link.ID, ChannelID: link.ChannelID, OfferID: link.OfferID, DestinationID: link.DestinationID, SubjectID: subject, SessionID: session, IPHash: iphash, RiskScore: risk, RiskReasons: riskReasons, Revenue: link.Revenue, Cost: link.Cost, AttributionPayout: link.Payout, ConfigVersion: link.ConfigVersion, RedirectStatus: 302, LatencyMS: time.Since(start).Milliseconds(), Selector: selector, RuleSetID: link.RuleSetID, Candidates: candidates, Excluded: excluded, FallbackReason: fallbackReason}
	if fallbackReason != "" {
		ev.TrafficbackDepth = 1
	}
	ev.RefererDomain = refererHost(c)
	ev.Device, ev.OS, ev.Browser = device, operatingSystem, browser
	for i := 0; i < 5; i++ {
		ev.SubIDs[i] = c.Query("sub" + string(rune('1'+i)))
	}
	b, _ := json.Marshal(ev)
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	pipe := s.redis.Pipeline()
	pipe.Set(ctx, "fx:attr:"+clickID, b, 72*time.Hour)
	pipe.Incr(ctx, freqKey)
	pipe.Expire(ctx, freqKey, 48*time.Hour)
	_, _ = pipe.Exec(ctx)
	// click_id distributes a very large channel across Kafka partitions; channel_id would create a hot partition.
	s.kafka.Produce(context.Background(), &kgo.Record{Topic: "traffic.events.v1", Key: []byte(clickID), Value: b}, func(record *kgo.Record, err error) {
		if err != nil {
			slog.Error("traffic event delivery failed", "click_id", clickID, "topic", record.Topic, "error", err)
		}
	})
	c.Redirect(http.StatusFound, target.String())
}

// quotaAndVisits reserves today's offer quota and reads the subject's visit count in one pipelined round trip.
// The keys hash to different slots, so they must stay separate commands rather than one script.
// Any Valkey error denies the quota, preserving the fail-closed cap behavior.
func (s *Service) quotaAndVisits(ctx context.Context, link Link, quotaKey, freqKey string) (bool, int64) {
	pipe := s.redis.Pipeline()
	quota := pipe.Eval(ctx, quotaScript, []string{quotaKey}, link.DailyClickCap, link.DailyConversionCap, link.DailyBudgetMicros, link.ChargeMicros, 172800)
	visits := pipe.Get(ctx, freqKey)
	_, _ = pipe.Exec(ctx)
	allowed, err := quota.Int()
	n, _ := visits.Int64()
	return err == nil && allowed == 1, n
}

func (s *Service) riskBlocked(subjectType, value string, link Link) bool {
	h := plainDigest(value)
	keys := []string{subjectType + ":global::" + h, subjectType + ":channel:" + link.ChannelID + ":" + h}
	if link.OfferID != "" {
		keys = append(keys, subjectType+":offer:"+link.OfferID+":"+h)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, k := range keys {
		if s.riskWhite[k] {
			return false
		}
	}
	for _, k := range keys {
		if s.riskBlack[k] {
			return true
		}
	}
	return false
}

func safeFallback(raw, depth string) bool {
	if raw == "" || depth != "" {
		return false
	}
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Hostname() != ""
}
func clientIP(c *gin.Context) string {
	host, _, err := net.SplitHostPort(c.Request.RemoteAddr)
	if err != nil {
		host = c.Request.RemoteAddr
	}
	peer := net.ParseIP(host)
	if peer != nil && (peer.IsPrivate() || peer.IsLoopback()) {
		xff := strings.Split(c.GetHeader("X-Forwarded-For"), ",")
		if len(xff) > 0 {
			candidate := strings.TrimSpace(xff[0])
			if net.ParseIP(candidate) != nil {
				return candidate
			}
		}
	}
	return host
}
func digest(key []byte, v string) string {
	h := hmac.New(sha256.New, key)
	_, _ = h.Write([]byte(v))
	return hex.EncodeToString(h.Sum(nil))[:32]
}
func plainDigest(v string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(v))))
	return hex.EncodeToString(sum[:])
}
func micros(v string) int64 {
	d, err := decimal.NewFromString(v)
	if err != nil {
		return 0
	}
	return d.Mul(decimal.New(1000000, 0)).IntPart()
}

const quotaScript = `local c=tonumber(redis.call('HGET',KEYS[1],'clicks') or '0');local v=tonumber(redis.call('HGET',KEYS[1],'conversions') or '0');local s=tonumber(redis.call('HGET',KEYS[1],'spend') or '0');local cap=tonumber(ARGV[1]);local vcap=tonumber(ARGV[2]);local budget=tonumber(ARGV[3]);local charge=tonumber(ARGV[4]);if(cap>0 and c+1>cap)or(vcap>0 and v>=vcap)or(budget>0 and s+charge>budget)then return 0 end;redis.call('HINCRBY',KEYS[1],'clicks',1);redis.call('HINCRBY',KEYS[1],'spend',charge);redis.call('EXPIRE',KEYS[1],ARGV[5]);return 1`

func cookieOrHash(c *gin.Context, name, seed string, key []byte, maxAge time.Duration) string {
	if v, e := c.Cookie(name); e == nil && len(v) == 32 {
		return v
	}
	v := digest(key, seed+uuid.NewString())
	http.SetCookie(c.Writer, &http.Cookie{Name: name, Value: v, Path: "/", MaxAge: int(maxAge.Seconds()), HttpOnly: true, Secure: c.Request.TLS != nil, SameSite: http.SameSiteLaxMode})
	return v
}
func refererHost(c *gin.Context) string {
	u, e := url.Parse(c.GetHeader("Referer"))
	if e != nil {
		return ""
	}
	return strings.ToLower(u.Hostname())
}
func classifyUA(ua string) (string, string, string) {
	l := strings.ToLower(ua)
	device := "desktop"
	if strings.Contains(l, "mobile") || strings.Contains(l, "android") {
		device = "mobile"
	}
	os := "other"
	for _, x := range []string{"android", "iphone", "windows", "mac os", "linux"} {
		if strings.Contains(l, x) {
			os = x
			break
		}
	}
	browser := "other"
	for _, x := range []string{"edg/", "chrome/", "firefox/", "safari/"} {
		if strings.Contains(l, x) {
			browser = strings.TrimSuffix(x, "/")
			break
		}
	}
	return device, os, browser
}
func riskScore(c *gin.Context, ip string) uint8 {
	score, _ := riskAssessment(c, ip)
	return score
}
func riskAssessment(c *gin.Context, ip string) (uint8, []string) {
	score := 0
	reasons := []string{}
	ua := strings.ToLower(c.GetHeader("User-Agent"))
	if ua == "" {
		score += 35
		reasons = append(reasons, "missing_user_agent")
	}
	for _, x := range []string{"bot", "crawler", "spider", "headless", "curl", "wget"} {
		if strings.Contains(ua, x) {
			score += 45
			reasons = append(reasons, "automation_user_agent")
			break
		}
	}
	if net.ParseIP(ip) == nil {
		score += 20
		reasons = append(reasons, "invalid_source_ip")
	}
	if c.GetHeader("Referer") == "" {
		score += 10
		reasons = append(reasons, "missing_referer")
	}
	if score > 100 {
		score = 100
	}
	return uint8(score), reasons
}
func env(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}
