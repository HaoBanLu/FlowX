-- +goose Up
CREATE TABLE fx_auth_sessions (
  id uuid PRIMARY KEY,
  user_id uuid NOT NULL REFERENCES fx_users(id) ON DELETE CASCADE,
  user_agent varchar(500) NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  last_seen_at timestamptz NOT NULL DEFAULT now(),
  expires_at timestamptz NOT NULL,
  revoked_at timestamptz
);
CREATE INDEX idx_auth_sessions_user_active ON fx_auth_sessions(user_id, created_at DESC) WHERE revoked_at IS NULL;

-- +goose Down
DROP TABLE IF EXISTS fx_auth_sessions;
