-- +goose Up
DROP VIEW IF EXISTS stats_minute_mv;
DROP TABLE IF EXISTS stats_minute;
CREATE TABLE IF NOT EXISTS stats_minute
(
  bucket DateTime('UTC'), channel_id UUID, offer_id UUID, link_id UUID,
  clicks AggregateFunction(count), revenue AggregateFunction(sum, Decimal64(6)),
  cost AggregateFunction(sum, Decimal64(6)), risk_sum AggregateFunction(sum, UInt16)
)
ENGINE = AggregatingMergeTree
PARTITION BY toYYYYMMDD(bucket)
ORDER BY (bucket, channel_id, offer_id, link_id)
TTL bucket + INTERVAL 30 DAY;

CREATE MATERIALIZED VIEW IF NOT EXISTS stats_minute_mv TO stats_minute AS
SELECT toStartOfMinute(event_time) bucket, channel_id, offer_id, link_id,
 countState() clicks, sumState(revenue) revenue, sumState(cost) cost, sumState(toUInt16(risk_score)) risk_sum
FROM click_events GROUP BY bucket,channel_id,offer_id,link_id;

-- +goose Down
DROP VIEW IF EXISTS stats_minute_mv;
DROP TABLE IF EXISTS stats_minute;
