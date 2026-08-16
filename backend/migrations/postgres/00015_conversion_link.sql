-- +goose Up
ALTER TABLE fx_conversions ADD COLUMN link_id uuid REFERENCES fx_tracking_links(id);
CREATE INDEX idx_conversions_link_time ON fx_conversions(link_id, occurred_at DESC, id) WHERE link_id IS NOT NULL;

-- +goose Down
DROP INDEX IF EXISTS idx_conversions_link_time;
ALTER TABLE fx_conversions DROP COLUMN IF EXISTS link_id;
