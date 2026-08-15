-- +goose Up
CREATE TABLE fx_exports (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(), created_by uuid NOT NULL REFERENCES fx_users(id),
 export_type varchar(32) NOT NULL CHECK(export_type IN('clicks','conversions')),
 status varchar(20) NOT NULL DEFAULT 'queued' CHECK(status IN('queued','running','succeeded','failed','expired')),
 filters jsonb NOT NULL DEFAULT '{}', object_path text, row_count bigint NOT NULL DEFAULT 0,
 error_message varchar(1000), created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now(),
 expires_at timestamptz NOT NULL DEFAULT now()+interval '24 hours'
);
CREATE INDEX idx_exports_creator_created ON fx_exports(created_by,created_at DESC);
CREATE INDEX idx_exports_queue ON fx_exports(created_at) WHERE status='queued';

CREATE TABLE fx_pending_conversions (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(), advertiser_id uuid NOT NULL REFERENCES fx_advertisers(id),
 click_id uuid NOT NULL, payload jsonb NOT NULL, status varchar(20) NOT NULL DEFAULT 'queued'
   CHECK(status IN('queued','resolved','failed')),
 attempt_count smallint NOT NULL DEFAULT 0, next_attempt_at timestamptz NOT NULL DEFAULT now(),
 last_error varchar(500), created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX idx_pending_conversions_queue ON fx_pending_conversions(next_attempt_at,id) WHERE status='queued';

-- +goose Down
DROP TABLE IF EXISTS fx_pending_conversions;
DROP TABLE IF EXISTS fx_exports;
