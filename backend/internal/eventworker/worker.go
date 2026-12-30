package eventworker

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"time"

	"flowx/backend/pkg/events"
	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/twmb/franz-go/pkg/kgo"
)

type Worker struct {
	kafka *kgo.Client
	ch    clickhouse.Conn
}

func New(ctx context.Context) (*Worker, error) {
	dsn := os.Getenv("FLOWX_CLICKHOUSE_DSN")
	if dsn == "" {
		return nil, errors.New("FLOWX_CLICKHOUSE_DSN required")
	}
	opt, err := clickhouse.ParseDSN(dsn)
	if err != nil {
		return nil, err
	}
	ch, err := clickhouse.Open(opt)
	if err != nil {
		return nil, err
	}
	if err = ch.Ping(ctx); err != nil {
		return nil, err
	}
	brokers := os.Getenv("FLOWX_KAFKA_BROKERS")
	if brokers == "" {
		brokers = "kafka:9092"
	}
	client, err := kgo.NewClient(kgo.SeedBrokers(brokers), kgo.ConsumerGroup("flowx-clickhouse-writer-v1"), kgo.ConsumeTopics("traffic.events.v1", "conversion.events.v1", "postback.events.v1"), kgo.DisableAutoCommit())
	if err != nil {
		return nil, err
	}
	return &Worker{kafka: client, ch: ch}, nil
}
func (w *Worker) Close() { w.kafka.Close(); _ = w.ch.Close() }
func (w *Worker) Run(ctx context.Context) error {
	for ctx.Err() == nil {
		fetch := w.kafka.PollRecords(ctx, 10000)
		if errs := fetch.Errors(); len(errs) > 0 {
			slog.Warn("kafka poll error", "error", errs[0].Err)
			continue
		}
		records := fetch.Records()
		if len(records) == 0 {
			continue
		}
		valid := make([]events.VisitEvent, 0, len(records))
		conversions := make([]events.Conversion, 0)
		postbacks := make([]events.Postback, 0)
		dlqFailed := false
		for _, r := range records {
			if r.Topic == "traffic.events.v1" {
				var ev events.VisitEvent
				if json.Unmarshal(r.Value, &ev) == nil && ev.SchemaVersion == events.SchemaVersion && validVisit(ev) {
					valid = append(valid, ev)
				} else if err := w.deadLetter(ctx, r, "invalid traffic event"); err != nil {
					slog.Error("dead letter publish failed", "error", err)
					dlqFailed = true
				}
			} else if r.Topic == "conversion.events.v1" {
				var ev events.Conversion
				if json.Unmarshal(r.Value, &ev) == nil && ev.SchemaVersion == events.SchemaVersion && validConversion(ev) {
					conversions = append(conversions, ev)
				} else if err := w.deadLetter(ctx, r, "invalid conversion event"); err != nil {
					slog.Error("dead letter publish failed", "error", err)
					dlqFailed = true
				}
			} else {
				var ev events.Postback
				if json.Unmarshal(r.Value, &ev) == nil && ev.SchemaVersion == events.SchemaVersion && validPostback(ev) {
					postbacks = append(postbacks, ev)
				} else if err := w.deadLetter(ctx, r, "invalid postback event"); err != nil {
					slog.Error("dead letter publish failed", "error", err)
					dlqFailed = true
				}
			}
		}
		if dlqFailed {
			time.Sleep(time.Second)
			continue
		}
		if len(valid) > 0 {
			if err := w.insert(ctx, valid); err != nil {
				slog.Error("clickhouse batch failed", "error", err, "count", len(valid))
				time.Sleep(time.Second)
				continue
			}
		}
		if len(conversions) > 0 {
			if err := w.insertConversions(ctx, conversions); err != nil {
				slog.Error("conversion batch failed", "error", err)
				time.Sleep(time.Second)
				continue
			}
		}
		if len(postbacks) > 0 {
			if err := w.insertPostbacks(ctx, postbacks); err != nil {
				slog.Error("postback batch failed", "error", err)
				time.Sleep(time.Second)
				continue
			}
		}
		if err := w.kafka.CommitRecords(ctx, records...); err != nil {
			slog.Warn("kafka commit failed", "error", err)
		}
	}
	return ctx.Err()
}
func validVisit(e events.VisitEvent) bool {
	ids := []string{e.EventID, e.RequestID, e.VisitID, e.ChannelID, e.LinkID, e.CustomerID, e.CustomerLinkID}
	for _, id := range ids {
		if _, err := uuid.Parse(id); err != nil {
			return false
		}
	}
	return !e.OccurredAt.IsZero() && len(e.SubjectID) == 32 && len(e.SessionID) == 32 && len(e.IPHash) == 32
}
func validConversion(e events.Conversion) bool {
	ids := []string{e.EventID, e.ConversionID, e.ClickID, e.AdvertiserID, e.ChannelID, e.OfferID}
	for _, id := range ids {
		if _, err := uuid.Parse(id); err != nil {
			return false
		}
	}
	return !e.OccurredAt.IsZero()
}
func validPostback(e events.Postback) bool {
	for _, id := range []string{e.EventID, e.DeliveryID, e.ConversionID, e.ChannelID} {
		if _, err := uuid.Parse(id); err != nil {
			return false
		}
	}
	return !e.OccurredAt.IsZero()
}
func (w *Worker) deadLetter(ctx context.Context, r *kgo.Record, reason string) error {
	copyRecord := &kgo.Record{Topic: r.Topic + ".dlq", Key: r.Key, Value: r.Value, Headers: []kgo.RecordHeader{{Key: "flowx-error", Value: []byte(reason)}, {Key: "flowx-original-topic", Value: []byte(r.Topic)}}}
	return w.kafka.ProduceSync(ctx, copyRecord).FirstErr()
}
func (w *Worker) insertConversions(ctx context.Context, items []events.Conversion) error {
	b, err := w.ch.PrepareBatch(ctx, `INSERT INTO conversion_events(event_id,event_time,conversion_id,click_id,advertiser_id,channel_id,offer_id,event_type,status,amount,payout,currency)`)
	if err != nil {
		return err
	}
	for _, e := range items {
		amount, _ := decimal.NewFromString(e.Amount)
		payout, _ := decimal.NewFromString(e.Payout)
		if err = b.Append(uuid.MustParse(e.EventID), e.OccurredAt, uuid.MustParse(e.ConversionID), uuid.MustParse(e.ClickID), uuid.MustParse(e.AdvertiserID), uuid.MustParse(e.ChannelID), uuid.MustParse(e.OfferID), e.EventType, e.Status, amount, payout, e.Currency); err != nil {
			return err
		}
	}
	return b.Send()
}
func (w *Worker) insertPostbacks(ctx context.Context, items []events.Postback) error {
	b, err := w.ch.PrepareBatch(ctx, `INSERT INTO postback_events(event_id,event_time,delivery_id,conversion_id,channel_id,status,attempt,http_status,latency_ms,error_class)`)
	if err != nil {
		return err
	}
	for _, e := range items {
		if err = b.Append(uuid.MustParse(e.EventID), e.OccurredAt, uuid.MustParse(e.DeliveryID), uuid.MustParse(e.ConversionID), uuid.MustParse(e.ChannelID), e.Status, e.Attempt, e.HTTPStatus, e.LatencyMS, e.ErrorClass); err != nil {
			return err
		}
	}
	return b.Send()
}
func (w *Worker) insert(ctx context.Context, items []events.VisitEvent) error {
	batch, err := w.ch.PrepareBatch(ctx, `INSERT INTO visit_events(event_id,event_time,received_at,request_id,visit_id,channel_id,link_id,customer_id,customer_link_id,anonymous_subject_id,session_id,ip_hash,device_type,os,browser,referer_domain,host,path,open_mode,visit_kind,ip_seq,overflow,billed_ip,risk_score,revenue,cost,latency_ms)`)
	if err != nil {
		return err
	}
	for _, e := range items {
		revenue, _ := decimal.NewFromString(e.Revenue)
		cost, _ := decimal.NewFromString(e.Cost)
		overflow, billed := uint8(0), uint8(0)
		if e.Overflow {
			overflow = 1
		}
		if e.BilledIP {
			billed = 1
		}
		if err = batch.Append(uuid.MustParse(e.EventID), e.OccurredAt, e.ReceivedAt, uuid.MustParse(e.RequestID), uuid.MustParse(e.VisitID), uuid.MustParse(e.ChannelID), uuid.MustParse(e.LinkID), uuid.MustParse(e.CustomerID), uuid.MustParse(e.CustomerLinkID), e.SubjectID, e.SessionID, e.IPHash, e.Device, e.OS, e.Browser, e.RefererDomain, e.Host, e.Path, e.OpenMode, e.VisitKind, uint16(e.IPSeq), overflow, billed, e.RiskScore, revenue, cost, uint32(e.LatencyMS)); err != nil {
			return err
		}
	}
	return batch.Send()
}

func (w *Worker) insertDecisionAudit(ctx context.Context, items []events.TrafficDecision) error {
	routingItems, trafficbackItems := []events.TrafficDecision{}, []events.TrafficDecision{}
	for _, e := range items {
		if e.Selector == "smart" {
			routingItems = append(routingItems, e)
		}
		if e.FallbackReason != "" {
			trafficbackItems = append(trafficbackItems, e)
		}
	}
	if len(routingItems) > 0 {
		b, err := w.ch.PrepareBatch(ctx, `INSERT INTO routing_events(event_id,event_time,click_id,channel_id,link_id,rule_set_id,stream_id,config_version,mode,candidates_json,excluded_json,scores_json,selected_offer_id,selected_destination_id,fallback_reason,latency_ms)`)
		if err != nil {
			return err
		}
		for _, e := range routingItems {
			ruleID, _ := uuid.Parse(e.RuleSetID)
			candidates, _ := json.Marshal(e.Candidates)
			excluded, _ := json.Marshal(e.Excluded)
			if err = b.Append(uuid.MustParse(e.EventID), e.OccurredAt, uuid.MustParse(e.ClickID), uuid.MustParse(e.ChannelID), uuid.MustParse(e.LinkID), ruleID, "", uint32(e.ConfigVersion), e.Selector, string(candidates), string(excluded), "{}", uuid.MustParse(e.OfferID), uuid.MustParse(e.DestinationID), e.FallbackReason, uint32(e.LatencyMS)); err != nil {
				return err
			}
		}
		if err = b.Send(); err != nil {
			return err
		}
	}
	if len(trafficbackItems) > 0 {
		b, err := w.ch.PrepareBatch(ctx, `INSERT INTO trafficback_events(event_id,event_time,click_id,channel_id,link_id,reason,depth,final_destination_id)`)
		if err != nil {
			return err
		}
		for _, e := range trafficbackItems {
			if err = b.Append(uuid.MustParse(e.EventID), e.OccurredAt, uuid.MustParse(e.ClickID), uuid.MustParse(e.ChannelID), uuid.MustParse(e.LinkID), e.FallbackReason, e.TrafficbackDepth, uuid.MustParse(e.DestinationID)); err != nil {
				return err
			}
		}
		return b.Send()
	}
	return nil
}
