-- +goose Up
ALTER TABLE fx_pending_conversions ADD COLUMN advertiser_order_id varchar(200);
ALTER TABLE fx_pending_conversions ADD COLUMN event_type varchar(64);
UPDATE fx_pending_conversions SET advertiser_order_id=payload->>'order_id',event_type=payload->>'event_type';
ALTER TABLE fx_pending_conversions ALTER COLUMN advertiser_order_id SET NOT NULL;
ALTER TABLE fx_pending_conversions ALTER COLUMN event_type SET NOT NULL;
CREATE UNIQUE INDEX idx_pending_conversion_identity ON fx_pending_conversions(advertiser_id,advertiser_order_id,event_type);

-- +goose Down
DROP INDEX IF EXISTS idx_pending_conversion_identity;
ALTER TABLE fx_pending_conversions DROP COLUMN IF EXISTS event_type,DROP COLUMN IF EXISTS advertiser_order_id;
