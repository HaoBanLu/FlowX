package business

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"
)

func validatePublicURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || u.User != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	if host == "localhost" || strings.HasSuffix(host, ".local") {
		return os.Getenv("FLOWX_ENV") == "development"
	}
	return validateTarget("https://" + host + "/")
}

func publicLinkURL(host string, port int, path string, tls bool) string {
	scheme := "http"
	if tls {
		scheme = "https"
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	omit := (tls && port == 443) || (!tls && port == 80)
	if omit {
		return scheme + "://" + host + path
	}
	return fmt.Sprintf("%s://%s:%d%s", scheme, host, port, path)
}

func portTLS(h *Handler, port int) bool {
	var tls bool
	_ = h.db.QueryRow(context.Background(), `SELECT tls_enabled FROM fx_entry_ports WHERE port=$1 AND enabled`, port).Scan(&tls)
	return tls
}

func (h *Handler) planPromoLink(ctx context.Context, in promoLinkInput, index int) (string, string, string, error) {
	var base string
	var wildcard bool
	var status string
	if err := h.db.QueryRow(ctx, `SELECT hostname,wildcard,status FROM fx_entry_domains WHERE id=$1`, in.DomainID).Scan(&base, &wildcard, &status); err != nil {
		return "", "", "", fmt.Errorf("domain not found")
	}
	if status != "active" {
		return "", "", "", fmt.Errorf("domain disabled")
	}
	var enabled bool
	if err := h.db.QueryRow(ctx, `SELECT enabled FROM fx_entry_ports WHERE port=$1`, in.Port).Scan(&enabled); err != nil || !enabled {
		return "", "", "", fmt.Errorf("port not allowed")
	}
	host := strings.ToLower(strings.TrimSpace(in.Hostname))
	if host == "" {
		if wildcard {
			host = randomLabel() + "." + base
		} else {
			host = base
		}
	}
	code := randomCode()
	path := ""
	mode := in.PathMode
	if mode == "" {
		mode = "prefix"
	}
	if mode == "custom" {
		path = normalizePath(in.CustomPath)
		if path == "" {
			return "", "", "", fmt.Errorf("custom path required")
		}
	} else {
		var prefix string
		_ = h.db.QueryRow(ctx, `SELECT path_prefix FROM fx_relay_settings WHERE id=1`).Scan(&prefix)
		if prefix == "" {
			prefix = "fx"
		}
		path = "/" + strings.Trim(prefix, "/") + "/" + code
		if mode == "html" {
			path += ".html"
		}
	}
	_ = index
	return host, path, code, nil
}

func (h *Handler) insertPromoLink(ctx context.Context, in promoLinkInput) (promoLink, error) {
	host, path, code, err := h.planPromoLink(ctx, in, 0)
	if err != nil {
		return promoLink{}, err
	}
	mode := in.PathMode
	if mode == "" {
		mode = "prefix"
	}
	var v promoLink
	err = h.db.QueryRow(ctx, `INSERT INTO fx_promo_links(channel_id,domain_id,hostname,port,path,short_code,path_mode)VALUES($1,$2,$3,$4,$5,$6,$7)RETURNING id,channel_id,domain_id,hostname,port,path,short_code,path_mode,status,created_at`, in.ChannelID, in.DomainID, host, in.Port, path, code, mode).Scan(&v.ID, &v.ChannelID, &v.DomainID, &v.Hostname, &v.Port, &v.Path, &v.ShortCode, &v.PathMode, &v.Status, &v.CreatedAt)
	if err != nil {
		return promoLink{}, err
	}
	v.URL = publicLinkURL(v.Hostname, v.Port, v.Path, portTLS(h, v.Port))
	return v, nil
}

func randomLabel() string {
	b := make([]byte, 5)
	_, _ = rand.Read(b)
	return strings.ToLower(hex.EncodeToString(b)[:8])
}
func randomCode() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return strings.ToLower(base64.RawURLEncoding.EncodeToString(b)[:10])
}
func normalizePath(raw string) string {
	p := strings.TrimSpace(raw)
	if p == "" {
		return ""
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return strings.TrimRight(p, "/")
}

func validEntryHost(raw string) bool {
	host := strings.ToLower(strings.TrimSpace(raw))
	if host == "localhost" {
		return os.Getenv("FLOWX_ENV") == "development"
	}
	if host == "" || strings.Contains(host, "..") || strings.HasPrefix(host, ".") || strings.HasSuffix(host, ".") {
		return false
	}
	for _, part := range strings.Split(host, ".") {
		if part == "" || len(part) > 63 {
			return false
		}
		for i, ch := range part {
			ok := (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9') || ch == '-'
			if !ok || ((i == 0 || i == len(part)-1) && ch == '-') {
				return false
			}
		}
	}
	return strings.Contains(host, ".")
}

func probeTarget(ctx context.Context, raw string) (string, bool, bool) {
	client, err := safePublicClient(ctx, raw)
	if err != nil {
		return "地址不安全或无法解析", false, false
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return "请求失败", false, false
	}
	resp, err := client.Do(req)
	if err != nil {
		return "目标不可达", true, false
	}
	defer resp.Body.Close()
	iframe := true
	xfo := strings.ToLower(resp.Header.Get("X-Frame-Options"))
	csp := strings.ToLower(resp.Header.Get("Content-Security-Policy"))
	if strings.Contains(xfo, "deny") || strings.Contains(xfo, "sameorigin") || strings.Contains(csp, "frame-ancestors 'none'") || strings.Contains(csp, "frame-ancestors 'self'") {
		iframe = false
	}
	if resp.StatusCode >= 500 {
		return fmt.Sprintf("目标返回 %d", resp.StatusCode), iframe, false
	}
	return "检测通过", iframe, true
}
func safePublicClient(ctx context.Context, raw string) (*http.Client, error) {
	if !validatePublicURL(raw) {
		return nil, fmt.Errorf("unsafe target")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, err
	}
	host := strings.ToLower(u.Hostname())
	if host == "localhost" || strings.HasSuffix(host, ".local") {
		if os.Getenv("FLOWX_ENV") != "development" {
			return nil, fmt.Errorf("unsafe target")
		}
		return &http.Client{Timeout: 8 * time.Second}, nil
	}
	return safeClient(ctx, "https://"+host+"/")
}

func (h *Handler) enqueueChannelLinks(ctx context.Context, channelID uuid.UUID, body string) {
	rows, err := h.db.Query(ctx, `SELECT chat_id FROM fx_channel_telegram_groups WHERE channel_id=$1 AND enabled`, channelID)
	if err != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var chat string
		if rows.Scan(&chat) == nil {
			_, _ = h.db.Exec(ctx, `INSERT INTO fx_telegram_outbox(channel_id,chat_id,body)VALUES($1,$2,$3)`, channelID, chat, body)
		}
	}
}

func (h *Handler) relayLoop(ctx context.Context) {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			h.flushTelegram(ctx)
			h.processPromoJob(ctx)
			h.maybeAutoRotate(ctx)
		}
	}
}

func (h *Handler) processPromoJob(ctx context.Context) {
	var id uuid.UUID
	var raw []byte
	if h.db.QueryRow(ctx, `UPDATE fx_jobs SET status='running',updated_at=now() WHERE id=(SELECT id FROM fx_jobs WHERE job_type='promo_batch_create' AND status='queued' ORDER BY created_at FOR UPDATE SKIP LOCKED LIMIT 1) RETURNING id,request_payload`).Scan(&id, &raw) != nil {
		return
	}
	var in struct {
		promoLinkInput
		Count int `json:"count"`
	}
	if json.Unmarshal(raw, &in) != nil {
		_, _ = h.db.Exec(ctx, `UPDATE fx_jobs SET status='failed',updated_at=now() WHERE id=$1`, id)
		return
	}
	success := 0
	var lines []string
	for i := 0; i < in.Count; i++ {
		link, err := h.insertPromoLink(ctx, in.promoLinkInput)
		if err == nil {
			success++
			lines = append(lines, link.URL)
		}
	}
	status := "succeeded"
	if success == 0 {
		status = "failed"
	} else if success < in.Count {
		status = "partially_succeeded"
	}
	_, _ = h.db.Exec(ctx, `UPDATE fx_jobs SET status=$2,success_count=$3,failed_count=$4,updated_at=now() WHERE id=$1`, id, status, success, in.Count-success)
	if success > 0 {
		h.writePromoJobResult(ctx, id, lines)
		h.enqueueChannelLinks(ctx, in.ChannelID, "推广链接通知\n"+strings.Join(lines, "\n"))
	}
}

func (h *Handler) writePromoJobResult(ctx context.Context, id uuid.UUID, urls []string) {
	dir := businessEnv("FLOWX_EXPORT_DIR", "/data/exports")
	if os.MkdirAll(dir, 0700) != nil {
		return
	}
	path := dir + string(os.PathSeparator) + id.String() + "-promo.csv"
	f, err := os.Create(path)
	if err != nil {
		return
	}
	_, _ = f.WriteString("url\n")
	for _, item := range urls {
		_, _ = f.WriteString(item + "\n")
	}
	_ = f.Close()
	_, _ = h.db.Exec(ctx, `UPDATE fx_jobs SET result_object_key=$2,expires_at=now()+interval '24 hours' WHERE id=$1`, id, path)
}

func (h *Handler) maybeAutoRotate(ctx context.Context) {
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		loc = time.FixedZone("CST", 8*3600)
	}
	now := time.Now().In(loc)
	var hour, minute, count int
	if h.db.QueryRow(ctx, `SELECT rotate_hour,rotate_minute,rotate_count FROM fx_relay_settings WHERE id=1`).Scan(&hour, &minute, &count) != nil {
		return
	}
	rows, err := h.db.Query(ctx, `SELECT id,rotate_interval_hours,rotate_count,last_rotated_at FROM fx_channels WHERE status='active' AND rotate_enabled`)
	if err != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		var interval, channelCount int
		var last *time.Time
		if rows.Scan(&id, &interval, &channelCount, &last) != nil {
			continue
		}
		due := false
		if interval == 24 {
			if now.Hour() == hour && now.Minute() == minute && (last == nil || last.In(loc).Format("2006-01-02") != now.Format("2006-01-02")) {
				due = true
			}
		} else if last == nil || now.Sub(last.In(loc)) >= time.Duration(interval)*time.Hour {
			due = true
		}
		if due {
			_, _ = h.rotateOneChannel(ctx, id)
		}
	}
}

func (h *Handler) rotateOneChannel(ctx context.Context, channelID uuid.UUID) (int, error) {
	var domainID uuid.UUID
	var port int
	err := h.db.QueryRow(ctx, `SELECT domain_id,port FROM fx_promo_links WHERE channel_id=$1 ORDER BY created_at DESC LIMIT 1`, channelID).Scan(&domainID, &port)
	if err != nil {
		return 0, fmt.Errorf("渠道还没有可参考的推广链接")
	}
	var count int
	_ = h.db.QueryRow(ctx, `SELECT rotate_count FROM fx_channels WHERE id=$1`, channelID).Scan(&count)
	if count < 1 {
		count = 1
	}
	_, _ = h.db.Exec(ctx, `UPDATE fx_promo_links SET status='retained',updated_at=now() WHERE channel_id=$1 AND status='active'`, channelID)
	created := 0
	var urls []string
	for i := 0; i < count; i++ {
		link, err := h.insertPromoLink(ctx, promoLinkInput{ChannelID: channelID, DomainID: domainID, Port: port, PathMode: "prefix"})
		if err == nil {
			created++
			urls = append(urls, link.URL)
		}
	}
	_, _ = h.db.Exec(ctx, `UPDATE fx_channels SET last_rotated_at=now(),updated_at=now() WHERE id=$1`, channelID)
	if created > 0 {
		h.enqueueChannelLinks(ctx, channelID, "推广链接变更\n"+strings.Join(urls, "\n"))
	}
	return created, nil
}

func (h *Handler) flushTelegram(ctx context.Context) {
	var tokenEnc []byte
	var proxy string
	if h.db.QueryRow(ctx, `SELECT telegram_bot_token_encrypted,telegram_proxy_url FROM fx_relay_settings WHERE id=1`).Scan(&tokenEnc, &proxy) != nil {
		return
	}
	if len(tokenEnc) == 0 {
		_, _ = h.db.Exec(ctx, `UPDATE fx_telegram_outbox SET status='failed',error_text='未配置机器人令牌' WHERE status='queued'`)
		return
	}
	token, err := openRelaySecret(tokenEnc)
	if err != nil {
		_, _ = h.db.Exec(ctx, `UPDATE fx_telegram_outbox SET status='failed',error_text='机器人令牌无法解密' WHERE status='queued'`)
		return
	}
	rows, err := h.db.Query(ctx, `SELECT id,chat_id,body FROM fx_telegram_outbox WHERE status='queued' ORDER BY created_at LIMIT 20`)
	if err != nil {
		return
	}
	defer rows.Close()
	client := &http.Client{Timeout: 10 * time.Second}
	if proxy != "" {
		if u, err := url.Parse(proxy); err == nil {
			client.Transport = &http.Transport{Proxy: http.ProxyURL(u)}
		}
	}
	for rows.Next() {
		var id uuid.UUID
		var chat, body string
		if rows.Scan(&id, &chat, &body) != nil {
			continue
		}
		payload, _ := json.Marshal(map[string]string{"chat_id": chat, "text": body})
		resp, err := client.Post("https://api.telegram.org/bot"+string(token)+"/sendMessage", "application/json", strings.NewReader(string(payload)))
		if err != nil {
			_, _ = h.db.Exec(ctx, `UPDATE fx_telegram_outbox SET status='failed',error_text=$2 WHERE id=$1`, id, err.Error())
			continue
		}
		_ = resp.Body.Close()
		if resp.StatusCode >= 300 {
			_, _ = h.db.Exec(ctx, `UPDATE fx_telegram_outbox SET status='failed',error_text=$2 WHERE id=$1`, id, fmt.Sprintf("http %d", resp.StatusCode))
			continue
		}
		_, _ = h.db.Exec(ctx, `UPDATE fx_telegram_outbox SET status='sent',sent_at=now() WHERE id=$1`, id)
	}
}

func relayDataKey() []byte {
	raw := os.Getenv("FLOWX_DATA_KEY")
	if raw == "" {
		raw = os.Getenv("FLOWX_JWT_SECRET")
	}
	sum := sha256.Sum256([]byte(strings.TrimSpace(raw)))
	return sum[:]
}
func sealRelaySecret(plain []byte) ([]byte, error) {
	block, err := aes.NewCipher(relayDataKey())
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err = io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	return append(nonce, gcm.Seal(nil, nonce, plain, []byte("flowx:telegram:v1"))...), nil
}
func openRelaySecret(value []byte) ([]byte, error) {
	block, err := aes.NewCipher(relayDataKey())
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(value) < gcm.NonceSize() {
		return nil, fmt.Errorf("invalid secret")
	}
	return gcm.Open(nil, value[:gcm.NonceSize()], value[gcm.NonceSize():], []byte("flowx:telegram:v1"))
}
