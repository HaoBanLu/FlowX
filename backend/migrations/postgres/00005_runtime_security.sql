-- +goose Up
ALTER TABLE fx_advertisers ADD COLUMN conversion_key_hash bytea;
ALTER TABLE fx_advertisers ADD COLUMN conversion_key_prefix varchar(16);
CREATE UNIQUE INDEX idx_advertisers_key_prefix ON fx_advertisers(conversion_key_prefix) WHERE conversion_key_prefix IS NOT NULL;

ALTER TABLE fx_tracking_links ADD COLUMN fallback_url text;
ALTER TABLE fx_tracking_links ADD COLUMN published_at timestamptz;
CREATE INDEX idx_links_runtime_lookup ON fx_tracking_links(short_code,domain_endpoint_id) WHERE status='active';

CREATE TABLE fx_api_nonces (
 advertiser_id uuid NOT NULL REFERENCES fx_advertisers(id), nonce varchar(128) NOT NULL,
 expires_at timestamptz NOT NULL, PRIMARY KEY(advertiser_id,nonce)
);
CREATE INDEX idx_api_nonces_expiry ON fx_api_nonces(expires_at);

-- +goose Down
DROP TABLE IF EXISTS fx_api_nonces;
ALTER TABLE fx_tracking_links DROP COLUMN IF EXISTS published_at, DROP COLUMN IF EXISTS fallback_url;
DROP INDEX IF EXISTS idx_advertisers_key_prefix;
ALTER TABLE fx_advertisers DROP COLUMN IF EXISTS conversion_key_prefix, DROP COLUMN IF EXISTS conversion_key_hash;
