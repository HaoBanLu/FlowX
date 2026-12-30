-- +goose Up
-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS visit_events (
  event_id UUID,
  event_date Date MATERIALIZED toDate(event_time),
  event_time DateTime64(3,'UTC'),
  received_at DateTime64(3,'UTC'),
  request_id UUID,
  visit_id UUID,
  channel_id UUID,
  link_id UUID,
  customer_id UUID,
  customer_link_id UUID,
  anonymous_subject_id FixedString(32),
  session_id FixedString(32),
  ip_hash FixedString(32),
  device_type LowCardinality(String),
  os LowCardinality(String),
  browser LowCardinality(String),
  referer_domain LowCardinality(String),
  host LowCardinality(String),
  path String,
  open_mode LowCardinality(String),
  visit_kind LowCardinality(String),
  ip_seq UInt16,
  overflow UInt8,
  billed_ip UInt8,
  risk_score UInt8,
  revenue Decimal64(6),
  cost Decimal64(6),
  latency_ms UInt32
) ENGINE=MergeTree PARTITION BY toYYYYMM(event_time)
ORDER BY (event_date, channel_id, customer_id, link_id, event_time, visit_id)
TTL event_time + INTERVAL 14 DAY DELETE
SETTINGS index_granularity=8192;
-- +goose StatementEnd

-- +goose Down
DROP TABLE IF EXISTS visit_events;
