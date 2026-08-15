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
		valid := make([]events.TrafficDecision, 0, len(records))
		conversions := make([]events.Conversion, 0)
		postbacks := make([]events.Postback, 0)
		dlqFailed := false
		for _, r := range records {
			if r.Topic == "traffic.events.v1" {
				var ev events.TrafficDecision
				if json.Unmarshal(r.Value, &ev) == nil && ev.SchemaVersion == events.SchemaVersion && validTraffic(ev) {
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
func validTraffic(e events.TrafficDecision) bool {
	ids := []string{e.EventID, e.RequestID, e.ClickID, e.ChannelID, e.OfferID, e.LinkID, e.DestinationID}
	for _, id := range ids {
		if _, err := uuid.Parse(id); err != nil {
			return false
		}
	}
	return !e.OccurredAt.IsZero()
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
func (w *Worker) insert(ctx context.Context, items []events.TrafficDecision) error {
	batch, err := w.ch.PrepareBatch(ctx, `INSERT INTO click_events(event_id,event_time,received_at,request_id,click_id,channel_id,offer_id,link_id,destination_id,source_click_id,anonymous_subject_id,session_id,ip_hash,ip_ciphertext,country,province,city,asn,isp,network_type,device_type,os,browser,referer_domain,sub1,sub2,sub3,sub4,sub5,risk_score,risk_reasons,revenue,cost,config_version,redirect_status,latency_ms)`)
	if err != nil {
		return err
	}
	attr, err := w.ch.PrepareBatch(ctx, `INSERT INTO click_attribution_index(click_id,event_time,channel_id,offer_id,link_id,destination_id,source_click_id,anonymous_subject_id,config_version,event_id)`)
	if err != nil {
		return err
	}
	for _, e := range items {
		eventID := uuid.MustParse(e.EventID)
		clickID := uuid.MustParse(e.ClickID)
		channelID := uuid.MustParse(e.ChannelID)
		offerID := uuid.MustParse(e.OfferID)
		linkID := uuid.MustParse(e.LinkID)
		destinationID := uuid.MustParse(e.DestinationID)
		requestID := uuid.MustParse(e.RequestID)
		revenue, _ := decimal.NewFromString(e.Revenue)
		cost, _ := decimal.NewFromString(e.Cost)
		if err = batch.Append(eventID, e.OccurredAt, e.ReceivedAt, requestID, clickID, channelID, offerID, linkID, destinationID, "", e.SubjectID, e.SessionID, e.IPHash, "", e.Country, "", "", uint32(0), "", "", e.Device, e.OS, e.Browser, e.RefererDomain, e.SubIDs[0], e.SubIDs[1], e.SubIDs[2], e.SubIDs[3], e.SubIDs[4], e.RiskScore, e.RiskReasons, revenue, cost, uint32(e.ConfigVersion), uint16(e.RedirectStatus), uint32(e.LatencyMS)); err != nil {
			return err
		}
		if err = attr.Append(clickID, e.OccurredAt, channelID, offerID, linkID, destinationID, "", e.SubjectID, uint32(e.ConfigVersion), eventID); err != nil {
			return err
		}
	}
	if err = batch.Send(); err != nil {
		return err
	}
	if err = attr.Send(); err != nil {
		return err
	}
	return w.insertDecisionAudit(ctx, items)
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
