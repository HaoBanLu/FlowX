-- +goose Up
CREATE TABLE fx_destination_health_history(
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(), destination_id uuid NOT NULL REFERENCES fx_destinations(id),
 status varchar(20) NOT NULL, http_status integer, latency_ms integer NOT NULL DEFAULT 0,
 error_class varchar(64), checked_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX idx_destination_health_history ON fx_destination_health_history(destination_id,checked_at DESC);
CREATE TABLE fx_data_deletion_requests(
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(), subject_hash bytea NOT NULL, status varchar(24) NOT NULL DEFAULT 'queued',
 requested_by uuid NOT NULL REFERENCES fx_users(id), reason varchar(500), requested_at timestamptz NOT NULL DEFAULT now(), completed_at timestamptz
);
-- +goose Down
DROP TABLE IF EXISTS fx_data_deletion_requests,fx_destination_health_history;
