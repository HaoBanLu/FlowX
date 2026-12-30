package business

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"

	"flowx/backend/internal/controlapi/auth"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type customer struct {
	ID         uuid.UUID `json:"id"`
	Name       string    `json:"name"`
	Status     string    `json:"status"`
	IPPrice    string    `json:"ip_price"`
	IPPVQuota  int       `json:"ip_pv_quota"`
	DailyIPCap *int64    `json:"daily_ip_cap"`
	SortOrder  int       `json:"sort_order"`
	Remark     string    `json:"remark"`
	LinkCount  int64     `json:"link_count"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}
type customerInput struct {
	Name       string `json:"name" binding:"required,max=160"`
	IPPrice    string `json:"ip_price" binding:"required"`
	IPPVQuota  int    `json:"ip_pv_quota" binding:"required,min=1,max=100"`
	DailyIPCap *int64 `json:"daily_ip_cap"`
	SortOrder  int    `json:"sort_order"`
	Remark     string `json:"remark" binding:"max=2000"`
}
type customerLink struct {
	ID            uuid.UUID  `json:"id"`
	CustomerID    uuid.UUID  `json:"customer_id"`
	CustomerName  string     `json:"customer_name"`
	Name          string     `json:"name"`
	TargetURL     string     `json:"target_url"`
	Weight        int        `json:"weight"`
	IFrameAllowed bool       `json:"iframe_allowed"`
	Status        string     `json:"status"`
	LastHealthAt  *time.Time `json:"last_health_at"`
	HealthNote    string     `json:"health_note"`
	CreatedAt     time.Time  `json:"created_at"`
}
type customerLinkInput struct {
	CustomerID    uuid.UUID `json:"customer_id" binding:"required"`
	Name          string    `json:"name" binding:"required,max=160"`
	TargetURL     string    `json:"target_url" binding:"required,max=2000"`
	Weight        int       `json:"weight"`
	IFrameAllowed *bool     `json:"iframe_allowed"`
}
type entryPort struct {
	Port       int  `json:"port"`
	TLSEnabled bool `json:"tls_enabled"`
	Enabled    bool `json:"enabled"`
}
type entryDomain struct {
	ID            uuid.UUID  `json:"id"`
	Hostname      string     `json:"hostname"`
	Wildcard      bool       `json:"wildcard"`
	AccessMode    string     `json:"access_mode"`
	Status        string     `json:"status"`
	LastCheckedAt *time.Time `json:"last_checked_at"`
	LastCheckNote string     `json:"last_check_note"`
	CreatedAt     time.Time  `json:"created_at"`
}
type entryDomainInput struct {
	Hostname   string `json:"hostname" binding:"required,max=253"`
	Wildcard   *bool  `json:"wildcard"`
	AccessMode string `json:"access_mode" binding:"omitempty,oneof=direct cdn"`
}
type promoLink struct {
	ID          uuid.UUID `json:"id"`
	ChannelID   uuid.UUID `json:"channel_id"`
	ChannelName string    `json:"channel_name"`
	DomainID    uuid.UUID `json:"domain_id"`
	Hostname    string    `json:"hostname"`
	Port        int       `json:"port"`
	Path        string    `json:"path"`
	ShortCode   string    `json:"short_code"`
	PathMode    string    `json:"path_mode"`
	Status      string    `json:"status"`
	URL         string    `json:"url"`
	CreatedAt   time.Time `json:"created_at"`
}
type promoLinkInput struct {
	ChannelID  uuid.UUID `json:"channel_id" binding:"required"`
	DomainID   uuid.UUID `json:"domain_id" binding:"required"`
	Port       int       `json:"port" binding:"required"`
	PathMode   string    `json:"path_mode" binding:"omitempty,oneof=prefix custom html"`
	CustomPath string    `json:"custom_path"`
	Hostname   string    `json:"hostname"`
}
type retainTarget struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	TargetURL string    `json:"target_url"`
	Weight    int       `json:"weight"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
}
type relaySettings struct {
	PathPrefix         string `json:"path_prefix"`
	DefaultOpenMode    string `json:"default_open_mode"`
	RotateHour         int    `json:"rotate_hour"`
	RotateMinute       int    `json:"rotate_minute"`
	RotateCount        int    `json:"rotate_count"`
	FallbackRetain     bool   `json:"fallback_retain"`
	TelegramConfigured bool   `json:"telegram_configured"`
	TelegramProxyURL   string `json:"telegram_proxy_url"`
}

func (h *Handler) registerRelayRoutes(r *gin.RouterGroup) {
	r.POST("/customers", h.createCustomer)
	r.PATCH("/customers/:id", h.updateCustomer)
	r.POST("/customers/:id/status", h.customerStatus)
	r.POST("/customer-links", h.createCustomerLink)
	r.GET("/customer-links", h.listCustomerLinks)
	r.PATCH("/customer-links/:id", h.updateCustomerLink)
	r.POST("/customer-links/:id/status", h.customerLinkStatus)
	r.POST("/customer-links/:id/health-check", h.healthCustomerLink)
	r.GET("/entry-ports", h.listEntryPorts)
	r.POST("/entry-ports", h.createEntryPort)
	r.POST("/entry-ports/:port/status", h.entryPortStatus)
	r.POST("/entry-domains", h.createEntryDomain)
	r.GET("/entry-domains", h.listEntryDomains)
	r.PATCH("/entry-domains/:id", h.updateEntryDomain)
	r.POST("/entry-domains/:id/status", h.entryDomainStatus)
	r.POST("/entry-domains/:id/health-check", h.healthEntryDomain)
	r.POST("/promo-links", h.createPromoLink)
	r.POST("/promo-links/:id/status", h.promoLinkStatus)
	r.POST("/promo-links/:id/retain", h.retainPromoLink)
	r.POST("/promo-links/:id/telegram", h.sendPromoTelegram)
	r.POST("/promo-links/batch", h.batchPromoLinks)
	r.POST("/promo-links/quick-batch", h.quickBatchPromoLinks)
	r.POST("/promo-links/preview", h.previewPromoLinks)
	r.GET("/retain-targets", h.listRetainTargets)
	r.POST("/retain-targets", h.createRetainTarget)
	r.PATCH("/retain-targets/:id", h.updateRetainTarget)
	r.POST("/retain-targets/:id/status", h.retainTargetStatus)
	r.GET("/relay-settings", h.getRelaySettings)
	r.PATCH("/relay-settings", h.updateRelaySettings)
	r.GET("/channels/:id/telegram-groups", h.listTelegramGroups)
	r.POST("/channels/:id/telegram-groups", h.createTelegramGroup)
	r.POST("/telegram-groups/:id/status", h.telegramGroupStatus)
	r.GET("/channels/:id/stats-scripts", h.listStatsScripts)
	r.POST("/channels/:id/stats-scripts", h.saveStatsScripts)
	r.POST("/channels/:id/rotate", h.rotateChannel)
	r.GET("/channels/:id/customers", h.listChannelCustomers)
	r.PUT("/channels/:id/customers", h.saveChannelCustomers)
	r.GET("/telegram-outbox", h.listTelegramOutbox)
	r.POST("/telegram-outbox/:id/retry", h.retryTelegram)
}

func (h *Handler) createCustomer(c *gin.Context) {
	var in customerInput
	if !bind(c, &in) {
		return
	}
	if in.SortOrder == 0 {
		in.SortOrder = 100
	}
	var v customer
	err := h.db.QueryRow(c, `INSERT INTO fx_customers(name,status,ip_price,ip_pv_quota,daily_ip_cap,sort_order,remark)VALUES($1,'disabled',$2::numeric,$3,$4,$5,$6)RETURNING id,name,status,ip_price::text,ip_pv_quota,daily_ip_cap,sort_order,COALESCE(remark,''),created_at,updated_at`, strings.TrimSpace(in.Name), in.IPPrice, in.IPPVQuota, in.DailyIPCap, in.SortOrder, in.Remark).Scan(&v.ID, &v.Name, &v.Status, &v.IPPrice, &v.IPPVQuota, &v.DailyIPCap, &v.SortOrder, &v.Remark, &v.CreatedAt, &v.UpdatedAt)
	if dbError(c, err) {
		return
	}
	h.log(c, "customer.create", "customer", v.ID)
	created(c, v)
}
func (h *Handler) listCustomers(c *gin.Context) {
	if u := auth.CurrentUser(c); u.RoleCode == "channel" {
		c.JSON(403, gin.H{"code": "FORBIDDEN"})
		return
	}
	status, name := c.Query("status"), c.Query("name")
	var total int64
	if dbError(c, h.db.QueryRow(c, `SELECT count(*) FROM fx_customers WHERE($1='' OR status=$1)AND($2='' OR name ILIKE '%'||$2||'%')`, status, name).Scan(&total)) {
		return
	}
	rows, err := h.db.Query(c, `SELECT c.id,c.name,c.status,c.ip_price::text,c.ip_pv_quota,c.daily_ip_cap,c.sort_order,COALESCE(c.remark,''),(SELECT count(*) FROM fx_customer_links l WHERE l.customer_id=c.id),c.created_at,c.updated_at FROM fx_customers c WHERE($1='' OR c.status=$1)AND($2='' OR c.name ILIKE '%'||$2||'%') ORDER BY c.ip_price DESC,c.sort_order,c.id LIMIT $3 OFFSET $4`, status, name, pageLimit(c), pageOffset(c))
	if dbError(c, err) {
		return
	}
	defer rows.Close()
	items := []customer{}
	for rows.Next() {
		var v customer
		if rows.Scan(&v.ID, &v.Name, &v.Status, &v.IPPrice, &v.IPPVQuota, &v.DailyIPCap, &v.SortOrder, &v.Remark, &v.LinkCount, &v.CreatedAt, &v.UpdatedAt) == nil {
			items = append(items, v)
		}
	}
	pagedOK(c, items, total)
}
func (h *Handler) updateCustomer(c *gin.Context) {
	id, yes := pathID(c)
	if !yes {
		return
	}
	var in customerInput
	if !bind(c, &in) {
		return
	}
	if in.SortOrder == 0 {
		in.SortOrder = 100
	}
	tag, err := h.db.Exec(c, `UPDATE fx_customers SET name=$2,ip_price=$3::numeric,ip_pv_quota=$4,daily_ip_cap=$5,sort_order=$6,remark=$7,updated_at=now() WHERE id=$1`, id, strings.TrimSpace(in.Name), in.IPPrice, in.IPPVQuota, in.DailyIPCap, in.SortOrder, in.Remark)
	if dbExec(c, tag, err) {
		return
	}
	h.log(c, "customer.update", "customer", id)
	ok(c, gin.H{"id": id})
}
func (h *Handler) customerStatus(c *gin.Context) {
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
	if in.Status == "active" {
		var links int
		if err := h.db.QueryRow(c, `SELECT count(*) FROM fx_customer_links WHERE customer_id=$1 AND status='active'`, id).Scan(&links); err != nil || links == 0 {
			c.JSON(http.StatusConflict, gin.H{"code": "NO_ACTIVE_CUSTOMER_LINK"})
			return
		}
	}
	tag, err := h.db.Exec(c, `UPDATE fx_customers SET status=$2,updated_at=now() WHERE id=$1`, id, in.Status)
	if dbExec(c, tag, err) {
		return
	}
	h.log(c, "customer.status", "customer", id)
	ok(c, gin.H{"id": id, "status": in.Status})
}

func (h *Handler) createCustomerLink(c *gin.Context) {
	var in customerLinkInput
	if !bind(c, &in) {
		return
	}
	if !validatePublicURL(in.TargetURL) {
		c.JSON(400, gin.H{"code": "INVALID_TARGET_URL"})
		return
	}
	if in.Weight <= 0 {
		in.Weight = 100
	}
	iframe := true
	if in.IFrameAllowed != nil {
		iframe = *in.IFrameAllowed
	}
	var v customerLink
	err := h.db.QueryRow(c, `INSERT INTO fx_customer_links(customer_id,name,target_url,weight,iframe_allowed)VALUES($1,$2,$3,$4,$5)RETURNING id,customer_id,name,target_url,weight,iframe_allowed,status,last_health_at,health_note,created_at`, in.CustomerID, strings.TrimSpace(in.Name), in.TargetURL, in.Weight, iframe).Scan(&v.ID, &v.CustomerID, &v.Name, &v.TargetURL, &v.Weight, &v.IFrameAllowed, &v.Status, &v.LastHealthAt, &v.HealthNote, &v.CreatedAt)
	if dbError(c, err) {
		return
	}
	h.log(c, "customer_link.create", "customer_link", v.ID)
	created(c, v)
}
func (h *Handler) listCustomerLinks(c *gin.Context) {
	customerID, status := c.Query("customer_id"), c.Query("status")
	var total int64
	if dbError(c, h.db.QueryRow(c, `SELECT count(*) FROM fx_customer_links l WHERE($1='' OR l.customer_id=$1::uuid)AND($2='' OR l.status=$2)`, customerID, status).Scan(&total)) {
		return
	}
	rows, err := h.db.Query(c, `SELECT l.id,l.customer_id,c.name,l.name,l.target_url,l.weight,l.iframe_allowed,l.status,l.last_health_at,l.health_note,l.created_at FROM fx_customer_links l JOIN fx_customers c ON c.id=l.customer_id WHERE($1='' OR l.customer_id=$1::uuid)AND($2='' OR l.status=$2) ORDER BY l.created_at DESC,l.id DESC LIMIT $3 OFFSET $4`, customerID, status, pageLimit(c), pageOffset(c))
	if dbError(c, err) {
		return
	}
	defer rows.Close()
	items := []customerLink{}
	for rows.Next() {
		var v customerLink
		if rows.Scan(&v.ID, &v.CustomerID, &v.CustomerName, &v.Name, &v.TargetURL, &v.Weight, &v.IFrameAllowed, &v.Status, &v.LastHealthAt, &v.HealthNote, &v.CreatedAt) == nil {
			items = append(items, v)
		}
	}
	pagedOK(c, items, total)
}
func (h *Handler) updateCustomerLink(c *gin.Context) {
	id, yes := pathID(c)
	if !yes {
		return
	}
	var in customerLinkInput
	if !bind(c, &in) {
		return
	}
	if !validatePublicURL(in.TargetURL) {
		c.JSON(400, gin.H{"code": "INVALID_TARGET_URL"})
		return
	}
	if in.Weight <= 0 {
		in.Weight = 100
	}
	iframe := true
	if in.IFrameAllowed != nil {
		iframe = *in.IFrameAllowed
	}
	tag, err := h.db.Exec(c, `UPDATE fx_customer_links SET customer_id=$2,name=$3,target_url=$4,weight=$5,iframe_allowed=$6,updated_at=now() WHERE id=$1`, id, in.CustomerID, strings.TrimSpace(in.Name), in.TargetURL, in.Weight, iframe)
	if dbExec(c, tag, err) {
		return
	}
	h.log(c, "customer_link.update", "customer_link", id)
	ok(c, gin.H{"id": id})
}
func (h *Handler) customerLinkStatus(c *gin.Context) {
	h.status(c, "fx_customer_links", "customer_link")
}
func (h *Handler) healthCustomerLink(c *gin.Context) {
	id, yes := pathID(c)
	if !yes {
		return
	}
	var target string
	if notFound(c, h.db.QueryRow(c, `SELECT target_url FROM fx_customer_links WHERE id=$1`, id).Scan(&target)) {
		return
	}
	note, iframeOK, healthy := probeTarget(c, target)
	status := "active"
	if !healthy {
		status = "unhealthy"
	}
	_, _ = h.db.Exec(c, `UPDATE fx_customer_links SET status=$2,iframe_allowed=$3,health_note=$4,last_health_at=now(),updated_at=now() WHERE id=$1`, id, status, iframeOK, note)
	h.log(c, "customer_link.health", "customer_link", id)
	ok(c, gin.H{"id": id, "status": status, "iframe_allowed": iframeOK, "health_note": note})
}

func (h *Handler) listEntryPorts(c *gin.Context) {
	rows, err := h.db.Query(c, `SELECT port,tls_enabled,enabled FROM fx_entry_ports ORDER BY port`)
	if dbError(c, err) {
		return
	}
	defer rows.Close()
	items := []entryPort{}
	for rows.Next() {
		var v entryPort
		if rows.Scan(&v.Port, &v.TLSEnabled, &v.Enabled) == nil {
			items = append(items, v)
		}
	}
	ok(c, items)
}
func (h *Handler) createEntryPort(c *gin.Context) {
	var in struct {
		Port       int   `json:"port" binding:"required,min=1,max=65535"`
		TLSEnabled *bool `json:"tls_enabled"`
	}
	if !bind(c, &in) {
		return
	}
	tls := in.Port == 443 || in.Port == 8443
	if in.TLSEnabled != nil {
		tls = *in.TLSEnabled
	}
	_, err := h.db.Exec(c, `INSERT INTO fx_entry_ports(port,tls_enabled,enabled)VALUES($1,$2,true) ON CONFLICT(port) DO UPDATE SET tls_enabled=EXCLUDED.tls_enabled,enabled=true`, in.Port, tls)
	if dbError(c, err) {
		return
	}
	ok(c, gin.H{"port": in.Port, "tls_enabled": tls, "enabled": true})
}
func (h *Handler) entryPortStatus(c *gin.Context) {
	port := c.Param("port")
	var in struct {
		Enabled bool `json:"enabled"`
	}
	if !bind(c, &in) {
		return
	}
	tag, err := h.db.Exec(c, `UPDATE fx_entry_ports SET enabled=$2 WHERE port=$1`, port, in.Enabled)
	if dbExec(c, tag, err) {
		return
	}
	ok(c, gin.H{"port": port, "enabled": in.Enabled})
}

func (h *Handler) createEntryDomain(c *gin.Context) {
	var in entryDomainInput
	if !bind(c, &in) {
		return
	}
	if !validEntryHost(in.Hostname) {
		c.JSON(400, gin.H{"code": "INVALID_HOSTNAME"})
		return
	}
	wildcard := true
	if in.Wildcard != nil {
		wildcard = *in.Wildcard
	}
	mode := in.AccessMode
	if mode == "" {
		mode = "direct"
	}
	var v entryDomain
	err := h.db.QueryRow(c, `INSERT INTO fx_entry_domains(hostname,wildcard,access_mode)VALUES(lower($1),$2,$3)RETURNING id,hostname,wildcard,access_mode,status,last_checked_at,last_check_note,created_at`, in.Hostname, wildcard, mode).Scan(&v.ID, &v.Hostname, &v.Wildcard, &v.AccessMode, &v.Status, &v.LastCheckedAt, &v.LastCheckNote, &v.CreatedAt)
	if dbError(c, err) {
		return
	}
	h.log(c, "entry_domain.create", "entry_domain", v.ID)
	created(c, v)
}
func (h *Handler) listEntryDomains(c *gin.Context) {
	var total int64
	if dbError(c, h.db.QueryRow(c, `SELECT count(*) FROM fx_entry_domains`).Scan(&total)) {
		return
	}
	rows, err := h.db.Query(c, `SELECT id,hostname,wildcard,access_mode,status,last_checked_at,last_check_note,created_at FROM fx_entry_domains ORDER BY hostname,id LIMIT $1 OFFSET $2`, pageLimit(c), pageOffset(c))
	if dbError(c, err) {
		return
	}
	defer rows.Close()
	items := []entryDomain{}
	for rows.Next() {
		var v entryDomain
		if rows.Scan(&v.ID, &v.Hostname, &v.Wildcard, &v.AccessMode, &v.Status, &v.LastCheckedAt, &v.LastCheckNote, &v.CreatedAt) == nil {
			items = append(items, v)
		}
	}
	pagedOK(c, items, total)
}
func (h *Handler) updateEntryDomain(c *gin.Context) {
	id, yes := pathID(c)
	if !yes {
		return
	}
	var in entryDomainInput
	if !bind(c, &in) {
		return
	}
	if !validEntryHost(in.Hostname) {
		c.JSON(400, gin.H{"code": "INVALID_HOSTNAME"})
		return
	}
	wildcard := true
	if in.Wildcard != nil {
		wildcard = *in.Wildcard
	}
	mode := in.AccessMode
	if mode == "" {
		mode = "direct"
	}
	tag, err := h.db.Exec(c, `UPDATE fx_entry_domains SET hostname=lower($2),wildcard=$3,access_mode=$4,updated_at=now() WHERE id=$1`, id, in.Hostname, wildcard, mode)
	if dbExec(c, tag, err) {
		return
	}
	h.log(c, "entry_domain.update", "entry_domain", id)
	ok(c, gin.H{"id": id})
}
func (h *Handler) entryDomainStatus(c *gin.Context) { h.status(c, "fx_entry_domains", "entry_domain") }
func (h *Handler) healthEntryDomain(c *gin.Context) {
	id, yes := pathID(c)
	if !yes {
		return
	}
	var host string
	if notFound(c, h.db.QueryRow(c, `SELECT hostname FROM fx_entry_domains WHERE id=$1`, id).Scan(&host)) {
		return
	}
	note := "解析检查完成"
	status := "active"
	if host != "localhost" {
		if _, err := net.LookupHost(host); err != nil {
			note = "解析检查失败"
			status = "unhealthy"
		}
	}
	_, _ = h.db.Exec(c, `UPDATE fx_entry_domains SET last_checked_at=now(),last_check_note=$2,status=$3,updated_at=now() WHERE id=$1`, id, note, status)
	ok(c, gin.H{"id": id, "hostname": host, "note": note, "status": status})
}

func (h *Handler) createPromoLink(c *gin.Context) {
	var in promoLinkInput
	if !bind(c, &in) {
		return
	}
	link, err := h.insertPromoLink(c, in)
	if err != nil {
		c.JSON(400, gin.H{"code": "LINK_CREATE_FAILED", "message": err.Error()})
		return
	}
	h.enqueueChannelLinks(c, in.ChannelID, "推广链接通知\n"+link.URL)
	h.log(c, "promo_link.create", "promo_link", link.ID)
	created(c, link)
}
func (h *Handler) previewPromoLinks(c *gin.Context) {
	var in struct {
		promoLinkInput
		Count int `json:"count"`
	}
	if !bind(c, &in) {
		return
	}
	if in.Count < 1 || in.Count > 1000 {
		in.Count = 1
	}
	items := []gin.H{}
	for i := 0; i < in.Count; i++ {
		host, path, code, err := h.planPromoLink(c, in.promoLinkInput, i)
		if err != nil {
			c.JSON(400, gin.H{"code": "LINK_PREVIEW_FAILED", "message": err.Error()})
			return
		}
		items = append(items, gin.H{"hostname": host, "path": path, "short_code": code, "url": publicLinkURL(host, in.Port, path, portTLS(h, in.Port))})
	}
	ok(c, gin.H{"items": items})
}
func (h *Handler) quickBatchPromoLinks(c *gin.Context) {
	var in struct {
		promoLinkInput
		Count int `json:"count"`
	}
	if !bind(c, &in) {
		return
	}
	if in.Count < 1 || in.Count > 20 {
		c.JSON(400, gin.H{"code": "INVALID_COUNT", "message": "单次最多同步生成 20 条"})
		return
	}
	links := []promoLink{}
	urls := []string{}
	for range in.Count {
		link, err := h.insertPromoLink(c, in.promoLinkInput)
		if err != nil {
			c.JSON(400, gin.H{"code": "LINK_CREATE_FAILED", "message": err.Error()})
			return
		}
		links = append(links, link)
		urls = append(urls, link.URL)
	}
	if len(urls) > 0 {
		h.enqueueChannelLinks(c, in.ChannelID, "推广链接通知\n"+strings.Join(urls, "\n"))
	}
	h.log(c, "promo_link.quick_batch", "channel", in.ChannelID)
	ok(c, gin.H{"items": links, "count": len(links)})
}

func (h *Handler) batchPromoLinks(c *gin.Context) {
	var in struct {
		promoLinkInput
		Count          int    `json:"count"`
		IdempotencyKey string `json:"idempotency_key" binding:"required"`
	}
	if !bind(c, &in) {
		return
	}
	if in.Count < 1 || in.Count > 100000 {
		c.JSON(400, gin.H{"code": "INVALID_COUNT"})
		return
	}
	raw, _ := json.Marshal(in)
	sum := sha256.Sum256(raw)
	user := auth.CurrentUser(c)
	var jobID uuid.UUID
	var status string
	err := h.db.QueryRow(c, `INSERT INTO fx_jobs(job_type,idempotency_key,request_hash,status,total_count,request_payload,created_by)VALUES('promo_batch_create',$1,$2,'queued',$3,$4,$5)ON CONFLICT(created_by,job_type,idempotency_key)DO UPDATE SET updated_at=fx_jobs.updated_at RETURNING id,status`, in.IdempotencyKey, fmt.Sprintf("%x", sum[:]), in.Count, raw, user.ID).Scan(&jobID, &status)
	if dbError(c, err) {
		return
	}
	c.JSON(http.StatusAccepted, gin.H{"code": "OK", "data": gin.H{"job_id": jobID, "status": status, "count": in.Count}})
}
func (h *Handler) listPromoLinks(c *gin.Context) {
	scope := ""
	if u := auth.CurrentUser(c); u.RoleCode == "channel" {
		_ = h.db.QueryRow(c, `SELECT id::text FROM fx_channels WHERE login_user_id=$1`, u.ID).Scan(&scope)
		if scope == "" {
			c.JSON(403, gin.H{"code": "CHANNEL_SCOPE_MISSING"})
			return
		}
	}
	channelID, status, keyword := c.Query("channel_id"), c.Query("status"), c.Query("keyword")
	if scope != "" {
		channelID = scope
	}
	var total int64
	if dbError(c, h.db.QueryRow(c, `SELECT count(*) FROM fx_promo_links l WHERE($1='' OR l.channel_id=$1::uuid)AND($2='' OR l.status=$2)AND($3='' OR l.short_code ILIKE $3||'%' OR l.hostname ILIKE '%'||$3||'%')`, channelID, status, keyword).Scan(&total)) {
		return
	}
	rows, err := h.db.Query(c, `SELECT l.id,l.channel_id,ch.name,l.domain_id,l.hostname,l.port,l.path,l.short_code,l.path_mode,l.status,l.created_at,p.tls_enabled FROM fx_promo_links l JOIN fx_channels ch ON ch.id=l.channel_id JOIN fx_entry_ports p ON p.port=l.port WHERE($1='' OR l.channel_id=$1::uuid)AND($2='' OR l.status=$2)AND($3='' OR l.short_code ILIKE $3||'%' OR l.hostname ILIKE '%'||$3||'%') ORDER BY l.created_at DESC,l.id DESC LIMIT $4 OFFSET $5`, channelID, status, keyword, pageLimit(c), pageOffset(c))
	if dbError(c, err) {
		return
	}
	defer rows.Close()
	items := []promoLink{}
	for rows.Next() {
		var v promoLink
		var tls bool
		if rows.Scan(&v.ID, &v.ChannelID, &v.ChannelName, &v.DomainID, &v.Hostname, &v.Port, &v.Path, &v.ShortCode, &v.PathMode, &v.Status, &v.CreatedAt, &tls) == nil {
			v.URL = publicLinkURL(v.Hostname, v.Port, v.Path, tls)
			items = append(items, v)
		}
	}
	pagedOK(c, items, total)
}
func (h *Handler) promoLinkStatus(c *gin.Context) {
	id, yes := pathID(c)
	if !yes {
		return
	}
	var in struct {
		Status string `json:"status" binding:"required,oneof=active retained disabled"`
	}
	if !bind(c, &in) {
		return
	}
	tag, err := h.db.Exec(c, `UPDATE fx_promo_links SET status=$2,updated_at=now() WHERE id=$1`, id, in.Status)
	if dbExec(c, tag, err) {
		return
	}
	h.log(c, "promo_link.status", "promo_link", id)
	ok(c, gin.H{"id": id, "status": in.Status})
}
func (h *Handler) retainPromoLink(c *gin.Context) {
	id, yes := pathID(c)
	if !yes {
		return
	}
	tag, err := h.db.Exec(c, `UPDATE fx_promo_links SET status='retained',updated_at=now() WHERE id=$1`, id)
	if dbExec(c, tag, err) {
		return
	}
	h.log(c, "promo_link.retain", "promo_link", id)
	ok(c, gin.H{"id": id, "status": "retained"})
}
func (h *Handler) sendPromoTelegram(c *gin.Context) {
	id, yes := pathID(c)
	if !yes {
		return
	}
	var channelID uuid.UUID
	var host, path string
	var port int
	var tls bool
	if notFound(c, h.db.QueryRow(c, `SELECT l.channel_id,l.hostname,l.port,l.path,p.tls_enabled FROM fx_promo_links l JOIN fx_entry_ports p ON p.port=l.port WHERE l.id=$1`, id).Scan(&channelID, &host, &port, &path, &tls)) {
		return
	}
	h.enqueueChannelLinks(c, channelID, "推广链接通知\n"+publicLinkURL(host, port, path, tls))
	ok(c, gin.H{"id": id, "queued": true})
}

func (h *Handler) listRetainTargets(c *gin.Context) {
	rows, err := h.db.Query(c, `SELECT id,name,target_url,weight,status,created_at FROM fx_retain_targets ORDER BY created_at DESC`)
	if dbError(c, err) {
		return
	}
	defer rows.Close()
	items := []retainTarget{}
	for rows.Next() {
		var v retainTarget
		if rows.Scan(&v.ID, &v.Name, &v.TargetURL, &v.Weight, &v.Status, &v.CreatedAt) == nil {
			items = append(items, v)
		}
	}
	ok(c, items)
}
func (h *Handler) createRetainTarget(c *gin.Context) {
	var in struct {
		Name      string `json:"name" binding:"required,max=160"`
		TargetURL string `json:"target_url" binding:"required"`
		Weight    int    `json:"weight"`
	}
	if !bind(c, &in) {
		return
	}
	if !validatePublicURL(in.TargetURL) {
		c.JSON(400, gin.H{"code": "INVALID_TARGET_URL"})
		return
	}
	if in.Weight <= 0 {
		in.Weight = 100
	}
	var v retainTarget
	err := h.db.QueryRow(c, `INSERT INTO fx_retain_targets(name,target_url,weight)VALUES($1,$2,$3)RETURNING id,name,target_url,weight,status,created_at`, in.Name, in.TargetURL, in.Weight).Scan(&v.ID, &v.Name, &v.TargetURL, &v.Weight, &v.Status, &v.CreatedAt)
	if dbError(c, err) {
		return
	}
	created(c, v)
}
func (h *Handler) updateRetainTarget(c *gin.Context) {
	id, yes := pathID(c)
	if !yes {
		return
	}
	var in struct {
		Name      string `json:"name" binding:"required,max=160"`
		TargetURL string `json:"target_url" binding:"required"`
		Weight    int    `json:"weight"`
	}
	if !bind(c, &in) || !validatePublicURL(in.TargetURL) {
		if in.TargetURL != "" && !validatePublicURL(in.TargetURL) {
			c.JSON(400, gin.H{"code": "INVALID_TARGET_URL"})
		}
		return
	}
	if in.Weight <= 0 {
		in.Weight = 100
	}
	tag, err := h.db.Exec(c, `UPDATE fx_retain_targets SET name=$2,target_url=$3,weight=$4,updated_at=now() WHERE id=$1`, id, in.Name, in.TargetURL, in.Weight)
	if dbExec(c, tag, err) {
		return
	}
	ok(c, gin.H{"id": id})
}
func (h *Handler) retainTargetStatus(c *gin.Context) {
	h.status(c, "fx_retain_targets", "retain_target")
}

func (h *Handler) getRelaySettings(c *gin.Context) {
	var v relaySettings
	var token []byte
	err := h.db.QueryRow(c, `SELECT path_prefix,default_open_mode,rotate_hour,rotate_minute,rotate_count,fallback_retain,telegram_bot_token_encrypted,telegram_proxy_url FROM fx_relay_settings WHERE id=1`).Scan(&v.PathPrefix, &v.DefaultOpenMode, &v.RotateHour, &v.RotateMinute, &v.RotateCount, &v.FallbackRetain, &token, &v.TelegramProxyURL)
	if dbError(c, err) {
		return
	}
	v.TelegramConfigured = len(token) > 0
	ok(c, v)
}
func (h *Handler) updateRelaySettings(c *gin.Context) {
	var in struct {
		PathPrefix       *string `json:"path_prefix"`
		DefaultOpenMode  *string `json:"default_open_mode"`
		RotateHour       *int    `json:"rotate_hour"`
		RotateMinute     *int    `json:"rotate_minute"`
		RotateCount      *int    `json:"rotate_count"`
		FallbackRetain   *bool   `json:"fallback_retain"`
		TelegramBotToken string  `json:"telegram_bot_token"`
		TelegramProxyURL *string `json:"telegram_proxy_url"`
	}
	if !bind(c, &in) {
		return
	}
	var current relaySettings
	var token []byte
	if err := h.db.QueryRow(c, `SELECT path_prefix,default_open_mode,rotate_hour,rotate_minute,rotate_count,fallback_retain,telegram_bot_token_encrypted,telegram_proxy_url FROM fx_relay_settings WHERE id=1`).Scan(&current.PathPrefix, &current.DefaultOpenMode, &current.RotateHour, &current.RotateMinute, &current.RotateCount, &current.FallbackRetain, &token, &current.TelegramProxyURL); err != nil {
		c.JSON(500, gin.H{"code": "DATABASE_ERROR"})
		return
	}
	if in.PathPrefix != nil && strings.TrimSpace(*in.PathPrefix) != "" {
		current.PathPrefix = strings.Trim(*in.PathPrefix, "/")
	}
	if in.DefaultOpenMode != nil && *in.DefaultOpenMode != "" {
		current.DefaultOpenMode = *in.DefaultOpenMode
	}
	if in.RotateHour != nil {
		current.RotateHour = *in.RotateHour
	}
	if in.RotateMinute != nil {
		current.RotateMinute = *in.RotateMinute
	}
	if in.RotateCount != nil && *in.RotateCount > 0 {
		current.RotateCount = *in.RotateCount
	}
	if in.FallbackRetain != nil {
		current.FallbackRetain = *in.FallbackRetain
	}
	if in.TelegramProxyURL != nil {
		current.TelegramProxyURL = *in.TelegramProxyURL
	}
	_, err := h.db.Exec(c, `UPDATE fx_relay_settings SET path_prefix=$1,default_open_mode=$2,rotate_hour=$3,rotate_minute=$4,rotate_count=$5,fallback_retain=$6,telegram_proxy_url=$7,updated_at=now() WHERE id=1`, current.PathPrefix, current.DefaultOpenMode, current.RotateHour, current.RotateMinute, current.RotateCount, current.FallbackRetain, current.TelegramProxyURL)
	if dbError(c, err) {
		return
	}
	if strings.TrimSpace(in.TelegramBotToken) != "" {
		sealed, sealErr := sealRelaySecret([]byte(strings.TrimSpace(in.TelegramBotToken)))
		if sealErr != nil {
			c.JSON(500, gin.H{"code": "ENCRYPT_FAILED"})
			return
		}
		_, _ = h.db.Exec(c, `UPDATE fx_relay_settings SET telegram_bot_token_encrypted=$1,updated_at=now() WHERE id=1`, sealed)
	}
	ok(c, gin.H{"saved": true})
}

func (h *Handler) listTelegramGroups(c *gin.Context) {
	id, yes := pathID(c)
	if !yes {
		return
	}
	rows, err := h.db.Query(c, `SELECT id,chat_id,title,enabled FROM fx_channel_telegram_groups WHERE channel_id=$1 ORDER BY created_at`, id)
	if dbError(c, err) {
		return
	}
	defer rows.Close()
	items := []gin.H{}
	for rows.Next() {
		var gid uuid.UUID
		var chat, title string
		var enabled bool
		if rows.Scan(&gid, &chat, &title, &enabled) == nil {
			items = append(items, gin.H{"id": gid, "chat_id": chat, "title": title, "enabled": enabled})
		}
	}
	ok(c, items)
}
func (h *Handler) createTelegramGroup(c *gin.Context) {
	id, yes := pathID(c)
	if !yes {
		return
	}
	var in struct {
		ChatID string `json:"chat_id" binding:"required,max=64"`
		Title  string `json:"title" binding:"max=160"`
	}
	if !bind(c, &in) {
		return
	}
	var gid uuid.UUID
	err := h.db.QueryRow(c, `INSERT INTO fx_channel_telegram_groups(channel_id,chat_id,title)VALUES($1,$2,$3)RETURNING id`, id, strings.TrimSpace(in.ChatID), in.Title).Scan(&gid)
	if dbError(c, err) {
		return
	}
	created(c, gin.H{"id": gid})
}
func (h *Handler) telegramGroupStatus(c *gin.Context) {
	id, yes := pathID(c)
	if !yes {
		return
	}
	var in struct {
		Enabled bool `json:"enabled"`
	}
	if !bind(c, &in) {
		return
	}
	_, _ = h.db.Exec(c, `UPDATE fx_channel_telegram_groups SET enabled=$2 WHERE id=$1`, id, in.Enabled)
	ok(c, gin.H{"id": id, "enabled": in.Enabled})
}
func (h *Handler) listStatsScripts(c *gin.Context) {
	id, yes := pathID(c)
	if !yes {
		return
	}
	rows, err := h.db.Query(c, `SELECT id,name,markup,placement,obfuscate,sort_order FROM fx_channel_stats_scripts WHERE channel_id=$1 ORDER BY sort_order,id`, id)
	if dbError(c, err) {
		return
	}
	defer rows.Close()
	items := []gin.H{}
	for rows.Next() {
		var sid uuid.UUID
		var name, markup, placement string
		var obfuscate bool
		var sort int
		if rows.Scan(&sid, &name, &markup, &placement, &obfuscate, &sort) == nil {
			items = append(items, gin.H{"id": sid, "name": name, "markup": markup, "placement": placement, "obfuscate": obfuscate, "sort_order": sort})
		}
	}
	ok(c, items)
}
func (h *Handler) saveStatsScripts(c *gin.Context) {
	id, yes := pathID(c)
	if !yes {
		return
	}
	var in struct {
		Items []struct {
			Name      string `json:"name"`
			Markup    string `json:"markup"`
			Placement string `json:"placement"`
			Obfuscate bool   `json:"obfuscate"`
			SortOrder int    `json:"sort_order"`
		} `json:"items"`
	}
	if !bind(c, &in) {
		return
	}
	_, _ = h.db.Exec(c, `DELETE FROM fx_channel_stats_scripts WHERE channel_id=$1`, id)
	for i, item := range in.Items {
		if strings.TrimSpace(item.Markup) == "" {
			continue
		}
		place := item.Placement
		if place != "body_end" {
			place = "head"
		}
		sort := item.SortOrder
		if sort == 0 {
			sort = (i + 1) * 10
		}
		_, _ = h.db.Exec(c, `INSERT INTO fx_channel_stats_scripts(channel_id,name,markup,placement,obfuscate,sort_order)VALUES($1,$2,$3,$4,$5,$6)`, id, item.Name, item.Markup, place, item.Obfuscate, sort)
	}
	ok(c, gin.H{"saved": true})
}
func (h *Handler) listChannelCustomers(c *gin.Context) {
	id, yes := pathID(c)
	if !yes {
		return
	}
	rows, err := h.db.Query(c, `SELECT customer_id FROM fx_channel_customers WHERE channel_id=$1`, id)
	if dbError(c, err) {
		return
	}
	defer rows.Close()
	ids := []uuid.UUID{}
	for rows.Next() {
		var cid uuid.UUID
		if rows.Scan(&cid) == nil {
			ids = append(ids, cid)
		}
	}
	ok(c, ids)
}
func (h *Handler) saveChannelCustomers(c *gin.Context) {
	id, yes := pathID(c)
	if !yes {
		return
	}
	var in struct {
		CustomerIDs []uuid.UUID `json:"customer_ids"`
	}
	if !bind(c, &in) {
		return
	}
	tx, err := h.db.Begin(c)
	if err != nil {
		c.JSON(500, gin.H{"code": "DATABASE_ERROR"})
		return
	}
	defer tx.Rollback(c)
	if _, err = tx.Exec(c, `DELETE FROM fx_channel_customers WHERE channel_id=$1`, id); err != nil {
		c.JSON(500, gin.H{"code": "DATABASE_ERROR"})
		return
	}
	for _, cid := range in.CustomerIDs {
		if _, err = tx.Exec(c, `INSERT INTO fx_channel_customers(channel_id,customer_id)VALUES($1,$2)`, id, cid); err != nil {
			c.JSON(409, gin.H{"code": "DATABASE_CONSTRAINT"})
			return
		}
	}
	if tx.Commit(c) != nil {
		c.JSON(500, gin.H{"code": "DATABASE_ERROR"})
		return
	}
	h.log(c, "channel.customers", "channel", id)
	ok(c, gin.H{"id": id, "customer_ids": in.CustomerIDs})
}
func (h *Handler) listTelegramOutbox(c *gin.Context) {
	rows, err := h.db.Query(c, `SELECT id,channel_id,chat_id,body,status,error_text,created_at,sent_at FROM fx_telegram_outbox ORDER BY created_at DESC LIMIT 100`)
	if dbError(c, err) {
		return
	}
	defer rows.Close()
	items := []gin.H{}
	for rows.Next() {
		var id, channel uuid.UUID
		var chat, body, status, errText string
		var created time.Time
		var sent *time.Time
		if rows.Scan(&id, &channel, &chat, &body, &status, &errText, &created, &sent) == nil {
			items = append(items, gin.H{"id": id, "channel_id": channel, "chat_id": chat, "body": body, "status": status, "error_text": errText, "created_at": created, "sent_at": sent})
		}
	}
	ok(c, items)
}
func (h *Handler) retryTelegram(c *gin.Context) {
	id, yes := pathID(c)
	if !yes {
		return
	}
	tag, err := h.db.Exec(c, `UPDATE fx_telegram_outbox SET status='queued',error_text='' WHERE id=$1 AND status='failed'`, id)
	if dbExec(c, tag, err) {
		return
	}
	ok(c, gin.H{"id": id, "status": "queued"})
}

func (h *Handler) rotateChannel(c *gin.Context) {
	id, yes := pathID(c)
	if !yes {
		return
	}
	n, err := h.rotateOneChannel(c, id)
	if err != nil {
		c.JSON(400, gin.H{"code": "ROTATE_FAILED", "message": err.Error()})
		return
	}
	ok(c, gin.H{"created": n})
}
