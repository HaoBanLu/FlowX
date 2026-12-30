package gateway

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"html"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"flowx/backend/pkg/events"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"github.com/twmb/franz-go/pkg/kgo"
)

type customerSnap struct {
	ID, Price, Cost string
	Quota           int
	DailyIPCap      int64
	Sort            int
	Allow           map[string]bool
	Links           []productSnap
}
type productSnap struct {
	ID, URL       string
	Weight        int
	IFrameAllowed bool
}
type promoSnap struct {
	ID, ChannelID, Host, Path, Status, OpenMode, ReferrerMode, ReferrerDomain, Cost string
	Port                                                                            int
	PageObfuscate, StatsKeepPlain, RetainEnabled                                    bool
	AllowCustomers                                                                  map[string]bool
	HeadScripts, BodyScripts                                                        []string
}
type retainSnap struct {
	URL    string
	Weight int
}
type snapshot struct {
	Links     map[string]promoSnap
	Customers []customerSnap
	Retain    []retainSnap
	Fallback  bool
	Prefix    string
}

type Service struct {
	db        *pgxpool.Pool
	redis     *redis.Client
	kafka     *kgo.Client
	salt      []byte
	probe     string
	mu        sync.RWMutex
	snap      snapshot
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
	rdb := redis.NewClient(&redis.Options{Addr: env("FLOWX_VALKEY_ADDR", "valkey:6379"), PoolSize: 100, MinIdleConns: 5})
	if err = rdb.Ping(ctx).Err(); err != nil {
		return nil, err
	}
	k, err := kgo.NewClient(kgo.SeedBrokers(env("FLOWX_KAFKA_BROKERS", "kafka:9092")))
	if err != nil {
		return nil, err
	}
	s := &Service{db: db, redis: rdb, kafka: k, salt: []byte(env("FLOWX_PRIVACY_SALT", "development-only-change-me")), probe: os.Getenv("FLOWX_PROBE_TOKEN"), snap: snapshot{Links: map[string]promoSnap{}}, riskBlack: map[string]bool{}, riskWhite: map[string]bool{}}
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
	next := snapshot{Links: map[string]promoSnap{}, Fallback: true, Prefix: "fx"}
	_ = s.db.QueryRow(ctx, `SELECT path_prefix,fallback_retain FROM fx_relay_settings WHERE id=1`).Scan(&next.Prefix, &next.Fallback)
	rows, err := s.db.Query(ctx, `SELECT l.id,l.channel_id,l.hostname,l.port,l.path,l.status,ch.open_mode,ch.referrer_mode,ch.referrer_domain,ch.page_obfuscate,ch.stats_keep_plain,ch.retain_enabled,ch.default_cost::text FROM fx_promo_links l JOIN fx_channels ch ON ch.id=l.channel_id AND ch.status='active' JOIN fx_entry_domains d ON d.id=l.domain_id AND d.status='active' WHERE l.status IN ('active','retained','disabled')`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var x promoSnap
		if err = rows.Scan(&x.ID, &x.ChannelID, &x.Host, &x.Port, &x.Path, &x.Status, &x.OpenMode, &x.ReferrerMode, &x.ReferrerDomain, &x.PageObfuscate, &x.StatsKeepPlain, &x.RetainEnabled, &x.Cost); err != nil {
			rows.Close()
			return err
		}
		x.AllowCustomers = map[string]bool{}
		next.Links[lookupKey(x.Host, x.Port, x.Path)] = x
	}
	rows.Close()
	allowRows, _ := s.db.Query(ctx, `SELECT channel_id::text,customer_id::text FROM fx_channel_customers`)
	if allowRows != nil {
		for allowRows.Next() {
			var ch, cu string
			if allowRows.Scan(&ch, &cu) == nil {
				for k, link := range next.Links {
					if link.ChannelID == ch {
						link.AllowCustomers[cu] = true
						next.Links[k] = link
					}
				}
			}
		}
		allowRows.Close()
	}
	scriptRows, _ := s.db.Query(ctx, `SELECT channel_id::text,markup,placement,obfuscate FROM fx_channel_stats_scripts ORDER BY sort_order,id`)
	scripts := map[string][][3]string{}
	if scriptRows != nil {
		for scriptRows.Next() {
			var ch, markup, place string
			var obf bool
			if scriptRows.Scan(&ch, &markup, &place, &obf) == nil {
				flag := "0"
				if obf {
					flag = "1"
				}
				scripts[ch] = append(scripts[ch], [3]string{markup, place, flag})
			}
		}
		scriptRows.Close()
	}
	for k, link := range next.Links {
		for _, item := range scripts[link.ChannelID] {
			rendered := renderScript(item[0], item[2] == "1" && !link.StatsKeepPlain)
			if item[1] == "body_end" {
				link.BodyScripts = append(link.BodyScripts, rendered)
			} else {
				link.HeadScripts = append(link.HeadScripts, rendered)
			}
		}
		next.Links[k] = link
	}
	custRows, err := s.db.Query(ctx, `SELECT c.id::text,c.ip_price::text,c.ip_pv_quota,COALESCE(c.daily_ip_cap,0),c.sort_order FROM fx_customers c WHERE c.status='active' ORDER BY c.ip_price DESC,c.sort_order ASC,c.id`)
	if err != nil {
		return err
	}
	customers := []customerSnap{}
	index := map[string]int{}
	for custRows.Next() {
		var c customerSnap
		if custRows.Scan(&c.ID, &c.Price, &c.Quota, &c.DailyIPCap, &c.Sort) == nil {
			c.Links = []productSnap{}
			index[c.ID] = len(customers)
			customers = append(customers, c)
		}
	}
	custRows.Close()
	linkRows, err := s.db.Query(ctx, `SELECT id::text,customer_id::text,target_url,weight,iframe_allowed FROM fx_customer_links WHERE status='active'`)
	if err != nil {
		return err
	}
	for linkRows.Next() {
		var p productSnap
		var cid string
		if linkRows.Scan(&p.ID, &cid, &p.URL, &p.Weight, &p.IFrameAllowed) == nil {
			if i, ok := index[cid]; ok {
				customers[i].Links = append(customers[i].Links, p)
			}
		}
	}
	linkRows.Close()
	filtered := []customerSnap{}
	for _, c := range customers {
		if len(c.Links) > 0 {
			filtered = append(filtered, c)
		}
	}
	next.Customers = filtered
	retainRows, _ := s.db.Query(ctx, `SELECT target_url,weight FROM fx_retain_targets WHERE status='active'`)
	if retainRows != nil {
		for retainRows.Next() {
			var r retainSnap
			if retainRows.Scan(&r.URL, &r.Weight) == nil {
				next.Retain = append(next.Retain, r)
			}
		}
		retainRows.Close()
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
	s.snap, s.riskBlack, s.riskWhite = next, black, white
	s.mu.Unlock()
	return nil
}

func (s *Service) Register(r *gin.Engine) {
	r.GET("/trafficback", s.safePage)
	r.NoRoute(s.handle)
}

func (s *Service) handle(c *gin.Context) {
	start := time.Now()
	c.Header("Cache-Control", "no-store")
	host, port := splitHostPort(c.Request.Host)
	path := c.Request.URL.Path
	if c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead {
		s.safePage(c)
		return
	}
	s.mu.RLock()
	link, ok := s.snap.Links[lookupKey(host, port, path)]
	if !ok {
		link, ok = s.snap.Links[lookupKey(devHostAlias(host), port, path)]
	}
	customers := append([]customerSnap{}, s.snap.Customers...)
	retain := append([]retainSnap{}, s.snap.Retain...)
	fallback := s.snap.Fallback
	s.mu.RUnlock()
	if !ok {
		if fallback {
			s.retainOrSafe(c, retain, promoSnap{}, start, true)
			return
		}
		s.safePage(c)
		return
	}
	probe := (s.probe != "" && c.GetHeader("X-FlowX-Probe") == s.probe) || c.Request.Method == http.MethodHead
	ip := clientIP(c)
	if s.riskBlocked("ip", ip, link.ChannelID) {
		c.JSON(http.StatusForbidden, gin.H{"code": "TRAFFIC_REJECTED"})
		return
	}
	visitID := uuid.Must(uuid.NewV7()).String()
	subject := cookieOrHash(c, "fx_subject", ip+"|"+c.GetHeader("User-Agent"), s.salt, 365*24*time.Hour)
	session := cookieOrHash(c, "fx_session", subject+"|"+start.UTC().Format("2006-01-02T15"), s.salt, 30*time.Minute)
	if link.Status != "active" {
		s.emitAndRetain(c, link, retain, visitID, subject, session, ip, start, probe)
		return
	}
	day := beijingDay(start)
	ipHash := digest(s.salt, ip)
	chosen, seq, billed := customerSnap{}, 0, false
	product := productSnap{}
	if !probe {
		chosen, seq, billed = s.pickCustomer(c, customers, link, ipHash, day)
		if chosen.ID != "" {
			product = pickProduct(chosen.Links, visitID)
		}
	} else if first := firstEligible(customers, link); first.ID != "" && len(first.Links) > 0 {
		chosen, product = first, first.Links[0]
	}
	if chosen.ID == "" || product.URL == "" {
		s.emitAndRetain(c, link, retain, visitID, subject, session, ip, start, probe)
		return
	}
	mode := link.OpenMode
	if mode == "iframe" && !product.IFrameAllowed {
		mode = "redirect"
	}
	s.applyReferrer(c, link)
	if !probe {
		s.emit(start, visitID, link, chosen, product, subject, session, ipHash, c, mode, "relay", seq, isOverflow(customers, link, chosen.ID), billed)
	}
	s.serveProduct(c, link, product.URL, mode)
}

func (s *Service) pickCustomer(ctx context.Context, customers []customerSnap, link promoSnap, ipHash, day string) (customerSnap, int, bool) {
	args := []any{0}
	keys := []string{"fx:ipday:" + day + ":" + ipHash}
	eligible := []customerSnap{}
	for _, cust := range customers {
		if len(link.AllowCustomers) > 0 && !link.AllowCustomers[cust.ID] {
			continue
		}
		eligible = append(eligible, cust)
		args = append(args, cust.ID, cust.Quota, cust.DailyIPCap)
		keys = append(keys, "fx:ipcap:"+day+":"+cust.ID)
	}
	args[0] = len(eligible)
	if len(eligible) == 0 {
		return customerSnap{}, 0, false
	}
	res, err := s.redis.Eval(ctx, pickScript, keys, args...).Slice()
	if err != nil || len(res) < 3 {
		return customerSnap{}, 0, false
	}
	id, _ := res[0].(string)
	seq, _ := res[1].(int64)
	billed, _ := res[2].(int64)
	for _, cust := range eligible {
		if cust.ID == id {
			return cust, int(seq), billed == 1
		}
	}
	return customerSnap{}, 0, false
}

func (s *Service) emitAndRetain(c *gin.Context, link promoSnap, retain []retainSnap, visitID, subject, session, ip string, start time.Time, probe bool) {
	if !probe && link.ID != "" {
		s.emit(start, visitID, link, customerSnap{}, productSnap{}, subject, session, digest(s.salt, ip), c, "redirect", "retain", 0, false, false)
	}
	if link.ID != "" && !link.RetainEnabled {
		s.safePage(c)
		return
	}
	s.retainOrSafe(c, retain, link, start, false)
}
func (s *Service) retainOrSafe(c *gin.Context, retain []retainSnap, _ promoSnap, _ time.Time, _ bool) {
	if target := pickRetain(retain); target != "" {
		c.Redirect(http.StatusFound, target)
		return
	}
	s.safePage(c)
}
func (s *Service) serveProduct(c *gin.Context, link promoSnap, target, mode string) {
	if c.Request.Method == http.MethodHead {
		c.Status(http.StatusOK)
		return
	}
	switch mode {
	case "redirect":
		if link.ReferrerMode == "fixed" {
			c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(statsThenHTML(link, target)))
			return
		}
		c.Redirect(http.StatusFound, target)
	case "stats_then_redirect":
		c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(statsThenHTML(link, target)))
	default:
		c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(iframeHTML(link, target)))
	}
}
func firstEligible(customers []customerSnap, link promoSnap) customerSnap {
	for _, cust := range customers {
		if len(link.AllowCustomers) > 0 && !link.AllowCustomers[cust.ID] {
			continue
		}
		if len(cust.Links) > 0 {
			return cust
		}
	}
	return customerSnap{}
}
func isOverflow(customers []customerSnap, link promoSnap, chosenID string) bool {
	first := firstEligible(customers, link)
	return chosenID != "" && first.ID != "" && chosenID != first.ID
}
func (s *Service) safePage(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(`<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>暂无可用内容</title></head><body style="font-family:system-ui;text-align:center;padding:15vh 1rem;color:#444"><h1>暂无可用内容</h1><p>请稍后再试。</p></body></html>`))
}

func (s *Service) emit(start time.Time, visitID string, link promoSnap, cust customerSnap, product productSnap, subject, session, ipHash string, c *gin.Context, mode, kind string, seq int, overflow, billed bool) {
	device, osName, browser := classifyUA(c.GetHeader("User-Agent"))
	risk, _ := riskAssessment(c, clientIP(c))
	revenue, cost := "0", link.Cost
	if billed {
		revenue = cust.Price
	}
	if cust.ID == "" {
		cust.ID = uuid.Nil.String()
	}
	if product.ID == "" {
		product.ID = uuid.Nil.String()
	}
	if link.ID == "" {
		link.ID = uuid.Nil.String()
		link.ChannelID = uuid.Nil.String()
	}
	ev := events.VisitEvent{SchemaVersion: 1, EventID: uuid.NewString(), EventType: "traffic.visit", OccurredAt: start.UTC(), ReceivedAt: time.Now().UTC(), RequestID: c.GetString("request_id"), VisitID: visitID, ChannelID: link.ChannelID, LinkID: link.ID, CustomerID: cust.ID, CustomerLinkID: product.ID, SubjectID: subject, SessionID: session, IPHash: ipHash, Device: device, OS: osName, Browser: browser, RefererDomain: refererHost(c), Host: c.Request.Host, Path: c.Request.URL.Path, OpenMode: mode, VisitKind: kind, IPSeq: seq, Overflow: overflow, BilledIP: billed, RiskScore: risk, Revenue: revenue, Cost: cost, LatencyMS: time.Since(start).Milliseconds()}
	if ev.RequestID == "" {
		ev.RequestID = uuid.NewString()
	}
	b, _ := json.Marshal(ev)
	s.kafka.Produce(context.Background(), &kgo.Record{Topic: "traffic.events.v1", Key: []byte(visitID), Value: b}, func(record *kgo.Record, err error) {
		if err != nil {
			slog.Error("traffic event delivery failed", "visit_id", visitID, "error", err)
		}
	})
}

func (s *Service) applyReferrer(c *gin.Context, link promoSnap) {
	switch link.ReferrerMode {
	case "hide":
		c.Header("Referrer-Policy", "no-referrer")
	case "fixed":
		c.Header("Referrer-Policy", "origin")
	default:
		c.Header("Referrer-Policy", "unsafe-url")
	}
}

func (s *Service) riskBlocked(subjectType, value, channelID string) bool {
	h := plainDigest(value)
	keys := []string{subjectType + ":global::" + h, subjectType + ":channel:" + channelID + ":" + h}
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

const pickScript = `local n=tonumber(ARGV[1]); local idx=2; for i=1,n do local id=ARGV[idx]; local quota=tonumber(ARGV[idx+1]); local cap=tonumber(ARGV[idx+2]); local used=tonumber(redis.call('HGET',KEYS[1],id) or '0'); local skip=0; if used>=quota then skip=1 elseif used==0 and cap>0 then local billed=tonumber(redis.call('GET',KEYS[i+1]) or '0'); if billed>=cap then skip=1 end end; if skip==0 then local seq=redis.call('HINCRBY',KEYS[1],id,1); redis.call('EXPIRE',KEYS[1],172800); local billed=0; if used==0 then billed=1; redis.call('INCR',KEYS[i+1]); redis.call('EXPIRE',KEYS[i+1],172800) end; return {id,seq,billed} end; idx=idx+3 end; return {'',0,0}`

func devHostAlias(host string) string {
	if os.Getenv("FLOWX_ENV") != "development" {
		return host
	}
	if host == "127.0.0.1" {
		return "localhost"
	}
	if host == "localhost" {
		return "127.0.0.1"
	}
	return host
}
func lookupKey(host string, port int, path string) string {
	if path == "" {
		path = "/"
	}
	return strings.ToLower(host) + ":" + itoa(port) + path
}
func splitHostPort(raw string) (string, int) {
	host := raw
	port := 80
	if h, p, err := net.SplitHostPort(raw); err == nil {
		host = h
		port = atoi(p)
	} else if strings.Contains(raw, ":") && !strings.Contains(raw, "]") {
		parts := strings.Split(raw, ":")
		host = parts[0]
		port = atoi(parts[1])
	}
	return strings.ToLower(host), port
}
func beijingDay(t time.Time) string {
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		loc = time.FixedZone("CST", 8*3600)
	}
	return t.In(loc).Format("20060102")
}
func pickProduct(items []productSnap, seed string) productSnap {
	if len(items) == 0 {
		return productSnap{}
	}
	total := 0
	for _, item := range items {
		total += item.Weight
	}
	if total <= 0 {
		return items[0]
	}
	n := int(sha256.Sum256([]byte(seed))[0]) % total
	for _, item := range items {
		if n < item.Weight {
			return item
		}
		n -= item.Weight
	}
	return items[0]
}
func pickRetain(items []retainSnap) string {
	if len(items) == 0 {
		return ""
	}
	total := 0
	for _, item := range items {
		total += item.Weight
	}
	if total <= 0 {
		return items[0].URL
	}
	n := int(time.Now().UnixNano() % int64(total))
	for _, item := range items {
		if n < item.Weight {
			return item.URL
		}
		n -= item.Weight
	}
	return items[0].URL
}
func iframeHTML(link promoSnap, target string) string {
	head := strings.Join(link.HeadScripts, "")
	body := strings.Join(link.BodyScripts, "")
	policy := "unsafe-url"
	if link.ReferrerMode == "hide" {
		policy = "no-referrer"
	} else if link.ReferrerMode == "fixed" {
		policy = "origin"
	}
	page := `<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">` + head + `<style>html,body,iframe{margin:0;padding:0;width:100%;height:100%;border:0;overflow:hidden}</style></head><body><iframe src="` + html.EscapeString(target) + `" allowfullscreen referrerpolicy="` + policy + `"></iframe>` + body + `</body></html>`
	if link.PageObfuscate {
		return `<!doctype html><html><head><meta charset="utf-8">` + head + `<script>document.write(atob("` + base64.StdEncoding.EncodeToString([]byte(page)) + `"))</script></head><body></body></html>`
	}
	return page
}
func statsThenHTML(link promoSnap, target string) string {
	head := strings.Join(link.HeadScripts, "")
	body := strings.Join(link.BodyScripts, "")
	referrer := "no-referrer-when-downgrade"
	if link.ReferrerMode == "hide" {
		referrer = "no-referrer"
	} else if link.ReferrerMode == "fixed" {
		referrer = "origin"
	}
	return `<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><meta name="referrer" content="` + referrer + `">` + head + `<meta http-equiv="refresh" content="1;url=` + html.EscapeString(target) + `"></head><body>` + body + `<script>location.replace(` + strconvQuote(target) + `)</script></body></html>`
}
func renderScript(markup string, obfuscate bool) string {
	if !obfuscate {
		return markup
	}
	return `<script>document.write(atob("` + base64.StdEncoding.EncodeToString([]byte(markup)) + `"))</script>`
}
func strconvQuote(v string) string {
	b, _ := json.Marshal(v)
	return string(b)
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
	osName := "other"
	for _, x := range []string{"android", "iphone", "windows", "mac os", "linux"} {
		if strings.Contains(l, x) {
			osName = x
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
	return device, osName, browser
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
func atoi(v string) int {
	n := 0
	for _, ch := range v {
		if ch < '0' || ch > '9' {
			return n
		}
		n = n*10 + int(ch-'0')
	}
	return n
}
func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	s := ""
	for v > 0 {
		s = string(rune('0'+v%10)) + s
		v /= 10
	}
	return s
}
