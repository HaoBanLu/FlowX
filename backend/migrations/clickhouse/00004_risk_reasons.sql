-- +goose Up
ALTER TABLE click_events ADD COLUMN IF NOT EXISTS risk_reasons Array(LowCardinality(String)) AFTER risk_score;
-- +goose Down
ALTER TABLE click_events DROP COLUMN IF EXISTS risk_reasons;
