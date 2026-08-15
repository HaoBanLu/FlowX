-- +goose Up
CREATE EXTENSION IF NOT EXISTS pgcrypto;

CREATE TABLE fx_roles (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  code varchar(32) NOT NULL UNIQUE,
  name varchar(64) NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE fx_users (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  username varchar(64) NOT NULL UNIQUE,
  display_name varchar(100) NOT NULL,
  password_salt bytea NOT NULL,
  password_hash bytea NOT NULL,
  role_id uuid NOT NULL REFERENCES fx_roles(id),
  status varchar(16) NOT NULL DEFAULT 'enabled' CHECK (status IN ('enabled','disabled','locked')),
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE fx_menus (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  parent_id uuid REFERENCES fx_menus(id),
  name varchar(64) NOT NULL,
  path varchar(160) NOT NULL UNIQUE,
  icon varchar(64) NOT NULL DEFAULT '',
  sort_order integer NOT NULL DEFAULT 0,
  enabled boolean NOT NULL DEFAULT true
);

CREATE TABLE fx_role_menus (
  role_id uuid NOT NULL REFERENCES fx_roles(id) ON DELETE CASCADE,
  menu_id uuid NOT NULL REFERENCES fx_menus(id) ON DELETE CASCADE,
  PRIMARY KEY (role_id, menu_id)
);

CREATE TABLE fx_audit_logs (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  actor_id uuid,
  action varchar(100) NOT NULL,
  resource_type varchar(64) NOT NULL,
  resource_id varchar(128),
  request_id uuid,
  reason text,
  before_digest jsonb,
  after_digest jsonb,
  source_ip_hash bytea,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX idx_audit_logs_actor_created ON fx_audit_logs (actor_id, created_at DESC);
CREATE INDEX idx_audit_logs_resource_created ON fx_audit_logs (resource_type, resource_id, created_at DESC);

INSERT INTO fx_roles (code, name) VALUES
 ('admin', '管理员'), ('operator', '运营'), ('finance', '财务'), ('channel', '渠道')
ON CONFLICT (code) DO NOTHING;

WITH roots(name, path, icon, sort_order) AS (VALUES
 ('工作台','/dashboard','DataAnalysis',10),
 ('联盟管理','/alliance','Connection',20),
 ('流量分发','/distribution','Promotion',30),
 ('数据中心','/data','TrendCharts',40),
 ('风险管理','/risk','Warning',50),
 ('系统管理','/system','Setting',60)
)
INSERT INTO fx_menus(name,path,icon,sort_order)
SELECT * FROM roots ON CONFLICT(path) DO NOTHING;

INSERT INTO fx_role_menus(role_id, menu_id)
SELECT r.id, m.id FROM fx_roles r CROSS JOIN fx_menus m
WHERE r.code IN ('admin','operator')
ON CONFLICT DO NOTHING;

INSERT INTO fx_role_menus(role_id, menu_id)
SELECT r.id, m.id FROM fx_roles r CROSS JOIN fx_menus m
WHERE r.code = 'finance' AND m.path IN ('/dashboard','/alliance','/data')
ON CONFLICT DO NOTHING;

INSERT INTO fx_role_menus(role_id, menu_id)
SELECT r.id, m.id FROM fx_roles r CROSS JOIN fx_menus m
WHERE r.code = 'channel' AND m.path IN ('/dashboard','/alliance','/data')
ON CONFLICT DO NOTHING;

-- +goose Down
DROP TABLE IF EXISTS fx_audit_logs;
DROP TABLE IF EXISTS fx_role_menus;
DROP TABLE IF EXISTS fx_menus;
DROP TABLE IF EXISTS fx_users;
DROP TABLE IF EXISTS fx_roles;
