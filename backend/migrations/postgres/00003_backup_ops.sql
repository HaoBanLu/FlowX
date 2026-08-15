-- +goose Up
CREATE TABLE fx_backup_policies (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),environment varchar(32) NOT NULL,source_type varchar(32) NOT NULL,schedule_cron varchar(64) NOT NULL,
 timezone varchar(64) NOT NULL,retain_valid_sets smallint NOT NULL DEFAULT 3 CHECK(retain_valid_sets>=1),repository_id uuid NOT NULL,
 enabled boolean NOT NULL DEFAULT true,version bigint NOT NULL DEFAULT 1,updated_at timestamptz NOT NULL DEFAULT now(),UNIQUE(environment,source_type)
);
CREATE TABLE fx_backup_sets (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),environment varchar(32) NOT NULL,source_type varchar(32) NOT NULL,backup_type varchar(24) NOT NULL,
 parent_backup_id uuid REFERENCES fx_backup_sets(id),engine_version varchar(64) NOT NULL,object_key varchar(512) NOT NULL UNIQUE,size_bytes bigint NOT NULL DEFAULT 0 CHECK(size_bytes>=0),
 sha256 char(64),status varchar(24) NOT NULL CHECK(status IN('queued','running','verifying','completed','failed','expired')),
 verified_at timestamptz,pinned_at timestamptz,retention_hold_reason text,created_at timestamptz NOT NULL DEFAULT now(),completed_at timestamptz
);
CREATE INDEX idx_backup_sets_retention ON fx_backup_sets(environment,source_type,completed_at DESC) WHERE status='completed' AND verified_at IS NOT NULL;
CREATE TABLE fx_restore_jobs (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),backup_set_id uuid NOT NULL REFERENCES fx_backup_sets(id),target_environment varchar(32) NOT NULL,target_time timestamptz,
 status varchar(24) NOT NULL CHECK(status IN('draft','pending_approval','approved','preparing','restoring','validating','ready_to_switch','completed','failed','rolled_back','cancelled')),
 requested_by uuid NOT NULL REFERENCES fx_users(id),approved_by uuid REFERENCES fx_users(id),approved_at timestamptz,protective_backup_id uuid REFERENCES fx_backup_sets(id),
 expected_version bigint NOT NULL DEFAULT 1,validation_summary jsonb,requested_at timestamptz NOT NULL DEFAULT now(),completed_at timestamptz,CHECK(approved_by IS NULL OR approved_by<>requested_by)
);
CREATE INDEX idx_restore_jobs_environment_status ON fx_restore_jobs(target_environment,status,requested_at DESC);

INSERT INTO fx_backup_policies(environment,source_type,schedule_cron,timezone,repository_id)
VALUES ('production','postgres','0 2 * * *','Asia/Shanghai',gen_random_uuid()),('production','clickhouse','0 2 * * *','Asia/Shanghai',gen_random_uuid())
ON CONFLICT(environment,source_type) DO NOTHING;

-- +goose Down
DROP TABLE IF EXISTS fx_restore_jobs,fx_backup_sets,fx_backup_policies CASCADE;
