-- +goose Up
-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS stats_hour (
 bucket DateTime('UTC'),channel_id UUID,offer_id UUID,link_id UUID,destination_id UUID,country FixedString(2),device_type LowCardinality(String),
 requests AggregateFunction(count),unique_visitors AggregateFunction(uniq,FixedString(32)),revenue AggregateFunction(sum,Decimal64(6)),
 cost AggregateFunction(sum,Decimal64(6)),risk_clicks AggregateFunction(countIf,UInt8)
) ENGINE=AggregatingMergeTree PARTITION BY toYYYYMM(bucket) ORDER BY(bucket,channel_id,offer_id,link_id,destination_id,country,device_type)
TTL bucket+INTERVAL 400 DAY DELETE;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE MATERIALIZED VIEW IF NOT EXISTS stats_hour_mv TO stats_hour AS SELECT
 toStartOfHour(event_time) bucket,channel_id,offer_id,link_id,destination_id,country,device_type,countState() requests,
 uniqState(anonymous_subject_id) unique_visitors,sumState(revenue) revenue,sumState(cost) cost,countIfState(risk_score>=70) risk_clicks
FROM click_events GROUP BY bucket,channel_id,offer_id,link_id,destination_id,country,device_type;
-- +goose StatementEnd

-- +goose Down
DROP VIEW IF EXISTS stats_hour_mv;
DROP TABLE IF EXISTS stats_hour;
