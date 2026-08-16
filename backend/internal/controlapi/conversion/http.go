package conversion

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"flowx/backend/internal/controlapi/auth"
	"flowx/backend/pkg/events"
	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"github.com/shopspring/decimal"
	"github.com/twmb/franz-go/pkg/kgo"
)

type Handler struct {
	db     *pgxpool.Pool
	redis  *redis.Client
	kafka  *kgo.Client
	cancel context.CancelFunc
	ch     clickhouse.Conn
}

func New(db *pgxpool.Pool) (*Handler, error) {
	r := redis.NewClient(&redis.Options{Addr: env("FLOWX_VALKEY_ADDR", "valkey:6379")})
	if err := r.Ping(context.Background()).Err(); err != nil {
		return nil, err
	}
	k, err := kgo.NewClient(kgo.SeedBrokers(env("FLOWX_KAFKA_BROKERS", "kafka:9092")))
	if err != nil {
		return nil, err
	}
	opt, err := clickhouse.ParseDSN(os.Getenv("FLOWX_CLICKHOUSE_DSN"))
	if err != nil {
		return nil, err
	}
	ch, err := clickhouse.Open(opt)
	if err != nil {
		return nil, err
	}
	if err = ch.Ping(context.Background()); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	h := &Handler{db: db, redis: r, kafka: k, cancel: cancel, ch: ch}
	go h.deliveryLoop(ctx)
	go h.pendingLoop(ctx)
	return h, nil
}
func (h *Handler) Close()                            { h.cancel(); _ = h.redis.Close(); h.kafka.Close(); _ = h.ch.Close() }
func (h *Handler) RegisterPublic(r *gin.RouterGroup) { r.POST("/events/conversions", h.receive) }
func (h *Handler) RegisterAdmin(r *gin.RouterGroup) {
	r.POST("/advertisers/:id/conversion-key", h.rotateKey)
	r.POST("/conversions/:id/status", h.status)
	h.registerPostbacks(r)
}
func (h *Handler) RegisterRead(r *gin.RouterGroup) {
	r.GET("/conversions", h.list)
	h.registerPostbackRead(r)
}
func (h *Handler) rotateKey(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(400, gin.H{"code": "INVALID_ID"})
		return
	}
	raw := make([]byte, 32)
	_, _ = rand.Read(raw)
	secret := base64.RawURLEncoding.EncodeToString(raw)
	sum := sha256.Sum256([]byte(secret))
	prefix := hex.EncodeToString(sum[:])[:12]
	tag, err := h.db.Exec(c, `UPDATE fx_advertisers SET conversion_key_hash=$2,conversion_key_prefix=$3,updated_at=now()WHERE id=$1`, id, sum[:], prefix)
	if err != nil || tag.RowsAffected() == 0 {
		c.JSON(404, gin.H{"code": "NOT_FOUND"})
		return
	}
	c.JSON(200, gin.H{"code": "OK", "data": gin.H{"key_prefix": prefix, "secret": secret, "signature_key_sha256": hex.EncodeToString(sum[:]), "warning": "secret is returned only once"}})
}

type input struct {
	ClickID    uuid.UUID `json:"click_id" binding:"required"`
	OrderID    string    `json:"order_id" binding:"required,max=200"`
	EventType  string    `json:"event_type" binding:"required,max=64"`
	Amount     string    `json:"amount"`
	OccurredAt time.Time `json:"occurred_at" binding:"required"`
}

func (h *Handler) receive(c *gin.Context) {
	body, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10))
	if err != nil {
		c.JSON(400, gin.H{"code": "INVALID_BODY"})
		return
	}
	prefix := c.GetHeader("X-FlowX-Key-Prefix")
	secret := c.GetHeader("X-FlowX-Key")
	ts := c.GetHeader("X-FlowX-Timestamp")
	nonce := c.GetHeader("X-FlowX-Nonce")
	sig := c.GetHeader("X-FlowX-Signature")
	unix, err := strconv.ParseInt(ts, 10, 64)
	if err != nil || time.Since(time.Unix(unix, 0)) > 5*time.Minute || time.Until(time.Unix(unix, 0)) > 5*time.Minute {
		c.JSON(401, gin.H{"code": "STALE_REQUEST"})
		return
	}
	var advertiserID uuid.UUID
	var stored []byte
	if h.db.QueryRow(c, `SELECT id,conversion_key_hash FROM fx_advertisers WHERE conversion_key_prefix=$1 AND status='active'`, prefix).Scan(&advertiserID, &stored) != nil {
		c.JSON(401, gin.H{"code": "INVALID_CREDENTIALS"})
		return
	}
	sum := sha256.Sum256([]byte(secret))
	if subtle.ConstantTimeCompare(sum[:], stored) != 1 {
		c.JSON(401, gin.H{"code": "INVALID_CREDENTIALS"})
		return
	}
	mac := hmac.New(sha256.New, stored)
	_, _ = mac.Write([]byte(ts + "\n" + nonce + "\n"))
	_, _ = mac.Write(body)
	expected := hex.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(expected), []byte(strings.ToLower(sig))) {
		c.JSON(401, gin.H{"code": "INVALID_SIGNATURE"})
		return
	}
	tag, err := h.db.Exec(c, `INSERT INTO fx_api_nonces(advertiser_id,nonce,expires_at)VALUES($1,$2,now()+interval '10 minutes')ON CONFLICT DO NOTHING`, advertiserID, nonce)
	if err != nil || tag.RowsAffected() == 0 {
		c.JSON(409, gin.H{"code": "REPLAYED_REQUEST"})
		return
	}
	var in input
	if json.Unmarshal(body, &in) != nil || in.ClickID == uuid.Nil || in.OrderID == "" || in.EventType == "" {
		c.JSON(400, gin.H{"code": "INVALID_ARGUMENT"})
		return
	}
	var click events.TrafficDecision
	raw, err := h.redis.Get(c, "fx:attr:"+in.ClickID.String()).Bytes()
	if err == nil {
		_ = json.Unmarshal(raw, &click)
	} else {
		click = h.lookupAttribution(c, in.ClickID)
	}
	if click.OfferID == "" {
		payload, _ := json.Marshal(in)
		var pendingID uuid.UUID
		err = h.db.QueryRow(c, `INSERT INTO fx_pending_conversions(advertiser_id,click_id,advertiser_order_id,event_type,payload)VALUES($1,$2,$3,$4,$5)ON CONFLICT(advertiser_id,advertiser_order_id,event_type)DO UPDATE SET updated_at=fx_pending_conversions.updated_at RETURNING id`, advertiserID, in.ClickID, in.OrderID, in.EventType, payload).Scan(&pendingID)
		if err != nil {
			c.JSON(500, gin.H{"code": "DATABASE_ERROR"})
			return
		}
		c.JSON(202, gin.H{"code": "ATTRIBUTION_PENDING", "data": gin.H{"pending_id": pendingID}})
		return
	}
	if clickAdv := h.offerAdvertiser(c, click.OfferID); clickAdv != advertiserID {
		c.JSON(403, gin.H{"code": "CLICK_ADVERTISER_MISMATCH"})
		return
	}
	revenue, payout := h.offerAmounts(c, click.OfferID)
	if in.Amount != "" {
		revenue = in.Amount
	}
	if click.AttributionPayout != "" {
		payout = click.AttributionPayout
	}
	conversionID := uuid.New()
	var created bool
	err = h.db.QueryRow(c, `INSERT INTO fx_conversions(id,advertiser_id,offer_id,channel_id,link_id,click_id,advertiser_order_id,event_type,status,amount,payout,currency,occurred_at)VALUES($1,$2,$3,$4,$5,$6,$7,$8,'approved',$9::numeric,$10::numeric,'CNY',$11)ON CONFLICT(advertiser_id,advertiser_order_id,event_type)DO UPDATE SET updated_at=fx_conversions.updated_at RETURNING id,(xmax=0)`, conversionID, advertiserID, click.OfferID, click.ChannelID, click.LinkID, in.ClickID, in.OrderID, in.EventType, revenue, payout, in.OccurredAt).Scan(&conversionID, &created)
	if err != nil {
		c.JSON(409, gin.H{"code": "CONVERSION_CONFLICT"})
		return
	}
	if created {
		h.recordQuota(c, click.OfferID, revenue)
		_, _ = h.db.Exec(c, `INSERT INTO fx_conversion_status_events(conversion_id,to_status,source)VALUES($1,'approved','advertiser_api')`, conversionID)
		_, _ = h.db.Exec(c, `INSERT INTO fx_postback_deliveries(conversion_id,template_id,idempotency_key,status,next_attempt_at)SELECT $1,id,$1::text||':'||id::text,'queued',now() FROM fx_postback_templates WHERE owner_type='channel' AND owner_id=$2 AND direction='outgoing' AND status='active' ON CONFLICT DO NOTHING`, conversionID, click.ChannelID)
		payload, _ := json.Marshal(events.Conversion{SchemaVersion: 1, EventID: uuid.NewString(), EventType: in.EventType, Status: "approved", OccurredAt: in.OccurredAt, ConversionID: conversionID.String(), ClickID: in.ClickID.String(), AdvertiserID: advertiserID.String(), ChannelID: click.ChannelID, OfferID: click.OfferID, Amount: revenue, Payout: payout, Currency: "CNY"})
		h.kafka.Produce(context.Background(), &kgo.Record{Topic: "conversion.events.v1", Key: []byte(click.ChannelID), Value: payload}, nil)
	}
	c.JSON(200, gin.H{"code": "OK", "data": gin.H{"conversion_id": conversionID, "created": created}})
}

func (h *Handler) pendingLoop(ctx context.Context) {
	t := time.NewTicker(15 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			h.resolvePending(ctx)
		}
	}
}

func (h *Handler) resolvePending(ctx context.Context) {
	rows, err := h.db.Query(ctx, `SELECT id,advertiser_id,payload FROM fx_pending_conversions WHERE status='queued' AND next_attempt_at<=now() ORDER BY next_attempt_at LIMIT 100`)
	if err != nil {
		return
	}
	defer rows.Close()
	type item struct {
		id, aid uuid.UUID
		raw     []byte
	}
	items := []item{}
	for rows.Next() {
		var v item
		if rows.Scan(&v.id, &v.aid, &v.raw) == nil {
			items = append(items, v)
		}
	}
	for _, v := range items {
		var in input
		if json.Unmarshal(v.raw, &in) != nil {
			_, _ = h.db.Exec(ctx, `UPDATE fx_pending_conversions SET status='failed',last_error='invalid payload',updated_at=now()WHERE id=$1`, v.id)
			continue
		}
		click := h.lookupAttribution(ctx, in.ClickID)
		if click.OfferID == "" {
			_, _ = h.db.Exec(ctx, `UPDATE fx_pending_conversions SET attempt_count=attempt_count+1,next_attempt_at=now()+interval '5 minutes',last_error='attribution not yet available',status=CASE WHEN attempt_count>=11 THEN 'failed' ELSE 'queued' END,updated_at=now()WHERE id=$1`, v.id)
			continue
		}
		if h.offerAdvertiserContext(ctx, click.OfferID) != v.aid {
			_, _ = h.db.Exec(ctx, `UPDATE fx_pending_conversions SET status='failed',last_error='advertiser mismatch',updated_at=now()WHERE id=$1`, v.id)
			continue
		}
		conversionID := uuid.New()
		var created bool
		revenue, payout := h.offerAmounts(ctx, click.OfferID)
		if in.Amount != "" {
			revenue = in.Amount
		}
		if click.AttributionPayout != "" {
			payout = click.AttributionPayout
		}
		err = h.db.QueryRow(ctx, `INSERT INTO fx_conversions(id,advertiser_id,offer_id,channel_id,link_id,click_id,advertiser_order_id,event_type,status,amount,payout,currency,occurred_at)VALUES($1,$2,$3,$4,$5,$6,$7,$8,'approved',$9::numeric,$10::numeric,'CNY',$11)ON CONFLICT(advertiser_id,advertiser_order_id,event_type)DO UPDATE SET updated_at=fx_conversions.updated_at RETURNING id,(xmax=0)`, conversionID, v.aid, click.OfferID, click.ChannelID, click.LinkID, in.ClickID, in.OrderID, in.EventType, revenue, payout, in.OccurredAt).Scan(&conversionID, &created)
		if err != nil {
			continue
		}
		if created {
			h.recordQuota(ctx, click.OfferID, revenue)
			_, _ = h.db.Exec(ctx, `INSERT INTO fx_conversion_status_events(conversion_id,to_status,source)VALUES($1,'approved','pending_resolver')`, conversionID)
			_, _ = h.db.Exec(ctx, `INSERT INTO fx_postback_deliveries(conversion_id,template_id,idempotency_key,status,next_attempt_at)SELECT $1,id,$1::text||':'||id::text,'queued',now()FROM fx_postback_templates WHERE owner_type='channel' AND owner_id=$2 AND direction='outgoing' AND status='active' ON CONFLICT DO NOTHING`, conversionID, click.ChannelID)
			payload, _ := json.Marshal(events.Conversion{SchemaVersion: 1, EventID: uuid.NewString(), EventType: in.EventType, Status: "approved", OccurredAt: in.OccurredAt, ConversionID: conversionID.String(), ClickID: in.ClickID.String(), AdvertiserID: v.aid.String(), ChannelID: click.ChannelID, OfferID: click.OfferID, Amount: revenue, Payout: payout, Currency: "CNY"})
			h.kafka.Produce(ctx, &kgo.Record{Topic: "conversion.events.v1", Key: []byte(click.ChannelID), Value: payload}, nil)
		}
		_, _ = h.db.Exec(ctx, `UPDATE fx_pending_conversions SET status='resolved',updated_at=now()WHERE id=$1`, v.id)
	}
}
func (h *Handler) offerAdvertiserContext(ctx context.Context, offer string) uuid.UUID {
	var id uuid.UUID
	_ = h.db.QueryRow(ctx, `SELECT advertiser_id FROM fx_offers WHERE id=$1`, offer).Scan(&id)
	return id
}
func (h *Handler) lookupAttribution(ctx context.Context, clickID uuid.UUID) events.TrafficDecision {
	var out events.TrafficDecision
	var channel, offer, link, destination uuid.UUID
	if h.ch.QueryRow(ctx, `SELECT channel_id,offer_id,link_id,destination_id FROM click_attribution_index WHERE click_id=? ORDER BY event_time DESC LIMIT 1`, clickID).Scan(&channel, &offer, &link, &destination) != nil {
		return out
	}
	var cost string
	if h.db.QueryRow(ctx, `SELECT default_cost_amount::text FROM fx_offers WHERE id=$1`, offer).Scan(&cost) != nil {
		return events.TrafficDecision{}
	}
	out.ClickID = clickID.String()
	out.ChannelID = channel.String()
	out.OfferID = offer.String()
	out.LinkID = link.String()
	out.DestinationID = destination.String()
	out.AttributionPayout = cost
	return out
}
func (h *Handler) offerAmounts(ctx context.Context, offer string) (string, string) {
	var revenue, cost string
	if h.db.QueryRow(ctx, `SELECT revenue_amount::text,default_cost_amount::text FROM fx_offers WHERE id=$1`, offer).Scan(&revenue, &cost) != nil {
		return "0", "0"
	}
	return revenue, cost
}
func (h *Handler) offerAdvertiser(c *gin.Context, offer string) uuid.UUID {
	var id uuid.UUID
	_ = h.db.QueryRow(c, `SELECT advertiser_id FROM fx_offers WHERE id=$1`, offer).Scan(&id)
	return id
}
func (h *Handler) list(c *gin.Context) {
	u := auth.CurrentUser(c)
	scope := ""
	if u.RoleCode == "channel" {
		if h.db.QueryRow(c, `SELECT id::text FROM fx_channels WHERE login_user_id=$1`, u.ID).Scan(&scope) != nil {
			c.JSON(403, gin.H{"code": "CHANNEL_SCOPE_MISSING"})
			return
		}
	}
	status, orderID := c.Query("status"), c.Query("order_id")
	from, to := c.Query("from"), c.Query("to")
	page, size := conversionPage(c)
	var total int64
	if err := h.db.QueryRow(c, `SELECT count(*) FROM fx_conversions WHERE($1='' OR channel_id=$1::uuid)AND($2='' OR status=$2)AND($3='' OR advertiser_order_id ILIKE '%'||$3||'%')AND($4='' OR received_at>=$4::timestamptz)AND($5='' OR received_at<$5::timestamptz)`, scope, status, orderID, from, to).Scan(&total); err != nil {
		c.JSON(500, gin.H{"code": "DATABASE_ERROR"})
		return
	}
	rows, err := h.db.Query(c, `SELECT id,advertiser_id,offer_id,channel_id,click_id,advertiser_order_id,event_type,status,amount::text,payout::text,currency,occurred_at,received_at FROM fx_conversions WHERE($1='' OR channel_id=$1::uuid)AND($2='' OR status=$2)AND($3='' OR advertiser_order_id ILIKE '%'||$3||'%')AND($4='' OR received_at>=$4::timestamptz)AND($5='' OR received_at<$5::timestamptz)ORDER BY received_at DESC LIMIT $6 OFFSET $7`, scope, status, orderID, from, to, size, (page-1)*size)
	if err != nil {
		c.JSON(500, gin.H{"code": "DATABASE_ERROR"})
		return
	}
	defer rows.Close()
	out := []gin.H{}
	for rows.Next() {
		var id, aid, cid uuid.UUID
		var oid, chid *uuid.UUID
		var order, event, status, amount, payout, currency string
		var occurred, received time.Time
		if rows.Scan(&id, &aid, &oid, &chid, &cid, &order, &event, &status, &amount, &payout, &currency, &occurred, &received) == nil {
			out = append(out, gin.H{"id": id, "advertiser_id": aid, "offer_id": oid, "channel_id": chid, "click_id": cid, "order_id": order, "event_type": event, "status": status, "amount": amount, "payout": payout, "currency": currency, "occurred_at": occurred, "received_at": received})
		}
	}
	c.JSON(200, gin.H{"code": "OK", "data": gin.H{"items": out, "page": page, "page_size": size, "total": total}})
}
func conversionPage(c *gin.Context) (int, int) {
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
func (h *Handler) status(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(400, gin.H{"code": "INVALID_ID"})
		return
	}
	var in struct {
		Status string `json:"status"`
		Reason string `json:"reason"`
	}
	if c.ShouldBindJSON(&in) != nil || (in.Status != "approved" && in.Status != "rejected" && in.Status != "refunded") {
		c.JSON(400, gin.H{"code": "INVALID_ARGUMENT"})
		return
	}
	tx, err := h.db.Begin(c)
	if err != nil {
		c.JSON(500, gin.H{"code": "DATABASE_ERROR"})
		return
	}
	defer tx.Rollback(c)
	var old string
	if tx.QueryRow(c, `SELECT status FROM fx_conversions WHERE id=$1 FOR UPDATE`, id).Scan(&old) != nil {
		c.JSON(404, gin.H{"code": "NOT_FOUND"})
		return
	}
	_, err = tx.Exec(c, `UPDATE fx_conversions SET status=$2,updated_at=now()WHERE id=$1`, id, in.Status)
	if err == nil {
		_, err = tx.Exec(c, `INSERT INTO fx_conversion_status_events(conversion_id,from_status,to_status,reason,source)VALUES($1,$2,$3,$4,'admin')`, id, old, in.Status, in.Reason)
	}
	if err != nil || tx.Commit(c) != nil {
		c.JSON(500, gin.H{"code": "DATABASE_ERROR"})
		return
	}
	c.JSON(200, gin.H{"code": "OK"})
}
func zero(v string) string {
	if v == "" {
		return "0"
	}
	return v
}
func (h *Handler) recordQuota(ctx context.Context, offer, revenue string) {
	var billing string
	if h.db.QueryRow(ctx, `SELECT billing_type FROM fx_offers WHERE id=$1`, offer).Scan(&billing) != nil {
		return
	}
	micros := int64(0)
	if billing != "cpc" {
		d, err := decimal.NewFromString(revenue)
		if err != nil {
			return
		}
		micros = d.Mul(decimal.New(1000000, 0)).IntPart()
	}
	key := "fx:quota:" + offer + ":" + time.Now().UTC().Format("20060102")
	p := h.redis.Pipeline()
	p.HIncrBy(ctx, key, "conversions", 1)
	p.HIncrBy(ctx, key, "spend", micros)
	p.Expire(ctx, key, 48*time.Hour)
	_, _ = p.Exec(ctx)
}
func env(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}
