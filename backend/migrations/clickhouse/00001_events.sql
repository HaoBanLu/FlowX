-- +goose Up
-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS click_events (
 event_id UUID,event_date Date MATERIALIZED toDate(event_time),event_time DateTime64(3,'UTC'),received_at DateTime64(3,'UTC'),request_id UUID,click_id UUID,
 channel_id UUID,offer_id UUID,link_id UUID,destination_id UUID,source_click_id String,anonymous_subject_id FixedString(32),session_id FixedString(32),
 ip_hash FixedString(32),ip_ciphertext String CODEC(ZSTD(3)),country FixedString(2),province LowCardinality(String),city LowCardinality(String),
 asn UInt32,isp LowCardinality(String),network_type LowCardinality(String),device_type LowCardinality(String),os LowCardinality(String),browser LowCardinality(String),
 referer_domain LowCardinality(String),sub1 String,sub2 String,sub3 String,sub4 String,sub5 String,risk_score UInt8,revenue Decimal64(6),cost Decimal64(6),
 config_version UInt32,redirect_status UInt16,latency_ms UInt32
) ENGINE=MergeTree PARTITION BY toYYYYMM(event_time) ORDER BY(event_date,channel_id,offer_id,link_id,event_time,click_id)
TTL event_time+INTERVAL 14 DAY DELETE SETTINGS index_granularity=8192;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS click_attribution_index (
 click_id UUID,event_time DateTime64(3,'UTC'),channel_id UUID,offer_id UUID,link_id UUID,destination_id UUID,source_click_id String,
 anonymous_subject_id FixedString(32),config_version UInt32,event_id UUID
) ENGINE=MergeTree PARTITION BY toYYYYMM(event_time) ORDER BY(click_id) TTL event_time+INTERVAL 90 DAY DELETE;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS routing_events (
 event_id UUID,event_time DateTime64(3,'UTC'),click_id UUID,channel_id UUID,link_id UUID,rule_set_id UUID,stream_id String,config_version UInt32,
 mode LowCardinality(String),candidates_json String,excluded_json String,scores_json String,selected_offer_id UUID,selected_destination_id UUID,
 fallback_reason LowCardinality(String),latency_ms UInt32
) ENGINE=MergeTree PARTITION BY toYYYYMM(event_time) ORDER BY(toDate(event_time),channel_id,link_id,event_time,click_id) TTL event_time+INTERVAL 14 DAY DELETE;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS trafficback_events (
 event_id UUID,event_time DateTime64(3,'UTC'),click_id UUID,channel_id UUID,link_id UUID,reason LowCardinality(String),depth UInt8,final_destination_id UUID
) ENGINE=MergeTree PARTITION BY toYYYYMM(event_time) ORDER BY(toDate(event_time),channel_id,event_time,click_id) TTL event_time+INTERVAL 14 DAY DELETE;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS conversion_events (
 event_id UUID,event_time DateTime64(3,'UTC'),conversion_id UUID,click_id UUID,advertiser_id UUID,channel_id UUID,offer_id UUID,
 event_type LowCardinality(String),status LowCardinality(String),amount Decimal64(6),payout Decimal64(6),currency FixedString(3)
) ENGINE=MergeTree PARTITION BY toYYYYMM(event_time) ORDER BY(toDate(event_time),channel_id,offer_id,event_time,conversion_id) TTL event_time+INTERVAL 90 DAY DELETE;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS postback_events (
 event_id UUID,event_time DateTime64(3,'UTC'),delivery_id UUID,conversion_id UUID,channel_id UUID,status LowCardinality(String),attempt UInt8,http_status UInt16,latency_ms UInt32,error_class LowCardinality(String)
) ENGINE=MergeTree PARTITION BY toYYYYMM(event_time) ORDER BY(toDate(event_time),channel_id,event_time,delivery_id) TTL event_time+INTERVAL 30 DAY DELETE;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS destination_health_events (
 event_id UUID,event_time DateTime64(3,'UTC'),destination_id UUID,status LowCardinality(String),http_status UInt16,latency_ms UInt32,error_class LowCardinality(String)
) ENGINE=MergeTree PARTITION BY toYYYYMM(event_time) ORDER BY(toDate(event_time),destination_id,event_time,event_id) TTL event_time+INTERVAL 30 DAY DELETE;
-- +goose StatementEnd

-- +goose Down
DROP TABLE IF EXISTS destination_health_events;
DROP TABLE IF EXISTS postback_events;
DROP TABLE IF EXISTS conversion_events;
DROP TABLE IF EXISTS trafficback_events;
DROP TABLE IF EXISTS routing_events;
DROP TABLE IF EXISTS click_attribution_index;
DROP TABLE IF EXISTS click_events;
