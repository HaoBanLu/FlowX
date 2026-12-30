-- +goose Up
ALTER TABLE fx_channels
  ADD COLUMN IF NOT EXISTS open_mode varchar(32) NOT NULL DEFAULT 'iframe',
  ADD COLUMN IF NOT EXISTS referrer_mode varchar(16) NOT NULL DEFAULT 'pass',
  ADD COLUMN IF NOT EXISTS referrer_domain varchar(253) NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS page_obfuscate boolean NOT NULL DEFAULT false,
  ADD COLUMN IF NOT EXISTS stats_keep_plain boolean NOT NULL DEFAULT true,
  ADD COLUMN IF NOT EXISTS rotate_enabled boolean NOT NULL DEFAULT false,
  ADD COLUMN IF NOT EXISTS rotate_interval_hours integer NOT NULL DEFAULT 24,
  ADD COLUMN IF NOT EXISTS rotate_count integer NOT NULL DEFAULT 1,
  ADD COLUMN IF NOT EXISTS retain_enabled boolean NOT NULL DEFAULT true,
  ADD COLUMN IF NOT EXISTS last_rotated_at timestamptz;

ALTER TABLE fx_channels DROP CONSTRAINT IF EXISTS fx_channels_open_mode_check;
ALTER TABLE fx_channels ADD CONSTRAINT fx_channels_open_mode_check CHECK (open_mode IN ('iframe','redirect','stats_then_redirect'));
ALTER TABLE fx_channels DROP CONSTRAINT IF EXISTS fx_channels_referrer_mode_check;
ALTER TABLE fx_channels ADD CONSTRAINT fx_channels_referrer_mode_check CHECK (referrer_mode IN ('pass','fixed','hide'));
ALTER TABLE fx_channels DROP CONSTRAINT IF EXISTS fx_channels_rotate_interval_check;
ALTER TABLE fx_channels ADD CONSTRAINT fx_channels_rotate_interval_check CHECK (rotate_interval_hours BETWEEN 1 AND 72);
ALTER TABLE fx_channels DROP CONSTRAINT IF EXISTS fx_channels_rotate_count_check;
ALTER TABLE fx_channels ADD CONSTRAINT fx_channels_rotate_count_check CHECK (rotate_count BETWEEN 1 AND 10);

CREATE TABLE fx_customers (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  name varchar(160) NOT NULL,
  status varchar(20) NOT NULL DEFAULT 'active' CHECK (status IN ('active','disabled')),
  ip_price numeric(20,6) NOT NULL DEFAULT 0 CHECK (ip_price >= 0),
  ip_pv_quota integer NOT NULL DEFAULT 3 CHECK (ip_pv_quota BETWEEN 1 AND 100),
  daily_ip_cap bigint CHECK (daily_ip_cap IS NULL OR daily_ip_cap >= 0),
  sort_order integer NOT NULL DEFAULT 100,
  remark text,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX idx_customers_status_sort ON fx_customers(status, ip_price DESC, sort_order, id);

CREATE TABLE fx_customer_links (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  customer_id uuid NOT NULL REFERENCES fx_customers(id),
  name varchar(160) NOT NULL,
  target_url text NOT NULL,
  weight integer NOT NULL DEFAULT 100 CHECK (weight > 0),
  iframe_allowed boolean NOT NULL DEFAULT true,
  status varchar(20) NOT NULL DEFAULT 'active' CHECK (status IN ('active','disabled','unhealthy')),
  last_health_at timestamptz,
  health_note varchar(200) NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX idx_customer_links_customer_status ON fx_customer_links(customer_id, status, id);

CREATE TABLE fx_entry_ports (
  port integer PRIMARY KEY CHECK (port BETWEEN 1 AND 65535),
  tls_enabled boolean NOT NULL DEFAULT true,
  enabled boolean NOT NULL DEFAULT true,
  created_at timestamptz NOT NULL DEFAULT now()
);
INSERT INTO fx_entry_ports(port, tls_enabled, enabled) VALUES
  (80, false, true), (443, true, true), (8080, false, true), (8088, false, true), (8443, true, true), (8686, false, true)
ON CONFLICT (port) DO NOTHING;

CREATE TABLE fx_entry_domains (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  hostname varchar(253) NOT NULL UNIQUE,
  wildcard boolean NOT NULL DEFAULT true,
  access_mode varchar(16) NOT NULL DEFAULT 'direct' CHECK (access_mode IN ('direct','cdn')),
  status varchar(20) NOT NULL DEFAULT 'active' CHECK (status IN ('active','disabled','unhealthy')),
  last_checked_at timestamptz,
  last_check_note varchar(300) NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE fx_promo_links (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  channel_id uuid NOT NULL REFERENCES fx_channels(id),
  domain_id uuid NOT NULL REFERENCES fx_entry_domains(id),
  hostname varchar(253) NOT NULL,
  port integer NOT NULL REFERENCES fx_entry_ports(port),
  path varchar(200) NOT NULL,
  short_code varchar(24) NOT NULL,
  path_mode varchar(20) NOT NULL DEFAULT 'prefix' CHECK (path_mode IN ('prefix','custom')),
  status varchar(20) NOT NULL DEFAULT 'active' CHECK (status IN ('active','retained','disabled')),
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (hostname, port, path)
);
CREATE INDEX idx_promo_links_channel_status ON fx_promo_links(channel_id, status, created_at DESC, id);
CREATE INDEX idx_promo_links_lookup ON fx_promo_links(hostname, port, path) WHERE status IN ('active','retained');

CREATE TABLE fx_retain_targets (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  name varchar(160) NOT NULL,
  target_url text NOT NULL,
  weight integer NOT NULL DEFAULT 100 CHECK (weight > 0),
  status varchar(20) NOT NULL DEFAULT 'active' CHECK (status IN ('active','disabled')),
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE fx_relay_settings (
  id smallint PRIMARY KEY DEFAULT 1 CHECK (id = 1),
  path_prefix varchar(32) NOT NULL DEFAULT 'fx',
  default_open_mode varchar(32) NOT NULL DEFAULT 'iframe',
  rotate_hour integer NOT NULL DEFAULT 0 CHECK (rotate_hour BETWEEN 0 AND 23),
  rotate_minute integer NOT NULL DEFAULT 10 CHECK (rotate_minute BETWEEN 0 AND 59),
  rotate_count integer NOT NULL DEFAULT 1 CHECK (rotate_count BETWEEN 1 AND 10),
  fallback_retain boolean NOT NULL DEFAULT true,
  telegram_bot_token_encrypted bytea,
  telegram_proxy_url varchar(500) NOT NULL DEFAULT '',
  updated_at timestamptz NOT NULL DEFAULT now()
);
INSERT INTO fx_relay_settings(id) VALUES (1) ON CONFLICT (id) DO NOTHING;

CREATE TABLE fx_channel_customers (
  channel_id uuid NOT NULL REFERENCES fx_channels(id) ON DELETE CASCADE,
  customer_id uuid NOT NULL REFERENCES fx_customers(id) ON DELETE CASCADE,
  PRIMARY KEY (channel_id, customer_id)
);

CREATE TABLE fx_channel_telegram_groups (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  channel_id uuid NOT NULL REFERENCES fx_channels(id) ON DELETE CASCADE,
  chat_id varchar(64) NOT NULL,
  title varchar(160) NOT NULL DEFAULT '',
  enabled boolean NOT NULL DEFAULT true,
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (channel_id, chat_id)
);

CREATE TABLE fx_channel_stats_scripts (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  channel_id uuid NOT NULL REFERENCES fx_channels(id) ON DELETE CASCADE,
  name varchar(80) NOT NULL,
  markup text NOT NULL,
  placement varchar(16) NOT NULL DEFAULT 'head' CHECK (placement IN ('head','body_end')),
  obfuscate boolean NOT NULL DEFAULT false,
  sort_order integer NOT NULL DEFAULT 100,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX idx_channel_stats_channel ON fx_channel_stats_scripts(channel_id, sort_order, id);

CREATE TABLE fx_telegram_outbox (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  channel_id uuid NOT NULL REFERENCES fx_channels(id),
  chat_id varchar(64) NOT NULL,
  body text NOT NULL,
  status varchar(20) NOT NULL DEFAULT 'queued' CHECK (status IN ('queued','sent','failed')),
  error_text varchar(500) NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  sent_at timestamptz
);
CREATE INDEX idx_telegram_outbox_queued ON fx_telegram_outbox(created_at, id) WHERE status='queued';

UPDATE fx_menus SET enabled=false WHERE path='/alliance' OR path LIKE '/alliance/%';
UPDATE fx_menus SET name='流量转发' WHERE path='/distribution';
UPDATE fx_menus SET enabled=false WHERE path IN ('/distribution/smart-links','/distribution/rules');
UPDATE fx_menus SET name='推广链接' WHERE path='/distribution/links';
UPDATE fx_menus SET name='入口域名' WHERE path='/distribution/domains';
UPDATE fx_menus SET name='转发报表' WHERE path='/distribution/reports';
UPDATE fx_menus SET name='访问明细' WHERE path='/distribution/clicks';
UPDATE fx_menus SET name='访问导出' WHERE path='/distribution/exports';

INSERT INTO fx_menus(name,path,icon,sort_order,parent_id)
SELECT '客户','/distribution/customers','OfficeBuilding',31,id FROM fx_menus WHERE path='/distribution'
ON CONFLICT(path) DO UPDATE SET name=EXCLUDED.name,parent_id=EXCLUDED.parent_id,sort_order=EXCLUDED.sort_order,enabled=true;
INSERT INTO fx_menus(name,path,icon,sort_order,parent_id)
SELECT '客户链接','/distribution/customer-links','Link',32,id FROM fx_menus WHERE path='/distribution'
ON CONFLICT(path) DO UPDATE SET name=EXCLUDED.name,parent_id=EXCLUDED.parent_id,sort_order=EXCLUDED.sort_order,enabled=true;
INSERT INTO fx_menus(name,path,icon,sort_order,parent_id)
SELECT '渠道','/distribution/channels','UserFilled',33,id FROM fx_menus WHERE path='/distribution'
ON CONFLICT(path) DO UPDATE SET name=EXCLUDED.name,parent_id=EXCLUDED.parent_id,sort_order=EXCLUDED.sort_order,enabled=true;
UPDATE fx_menus SET sort_order=34 WHERE path='/distribution/links';
UPDATE fx_menus SET sort_order=35 WHERE path='/distribution/domains';
INSERT INTO fx_menus(name,path,icon,sort_order,parent_id)
SELECT '留存与换链','/distribution/retain','Refresh',36,id FROM fx_menus WHERE path='/distribution'
ON CONFLICT(path) DO UPDATE SET name=EXCLUDED.name,parent_id=EXCLUDED.parent_id,sort_order=EXCLUDED.sort_order,enabled=true;
UPDATE fx_menus SET sort_order=37 WHERE path='/distribution/reports';
UPDATE fx_menus SET sort_order=38 WHERE path='/distribution/clicks';
UPDATE fx_menus SET sort_order=39 WHERE path='/distribution/exports';
UPDATE fx_menus SET sort_order=40 WHERE path='/distribution/jobs';
INSERT INTO fx_menus(name,path,icon,sort_order,parent_id)
SELECT 'Telegram 设置','/system/telegram','ChatDotRound',63,id FROM fx_menus WHERE path='/system'
ON CONFLICT(path) DO UPDATE SET name=EXCLUDED.name,parent_id=EXCLUDED.parent_id,sort_order=EXCLUDED.sort_order,enabled=true;

INSERT INTO fx_role_menus(role_id,menu_id)
SELECT r.id,m.id FROM fx_roles r CROSS JOIN fx_menus m
WHERE r.code IN ('admin','operator') AND m.path IN ('/distribution/customers','/distribution/customer-links','/distribution/channels','/distribution/retain')
ON CONFLICT DO NOTHING;
INSERT INTO fx_role_menus(role_id,menu_id)
SELECT r.id,m.id FROM fx_roles r CROSS JOIN fx_menus m
WHERE r.code='admin' AND m.path='/system/telegram'
ON CONFLICT DO NOTHING;
INSERT INTO fx_role_menus(role_id,menu_id)
SELECT r.id,m.id FROM fx_roles r CROSS JOIN fx_menus m
WHERE r.code='channel' AND m.path IN ('/distribution','/distribution/links','/distribution/reports','/distribution/clicks','/distribution/exports')
ON CONFLICT DO NOTHING;
INSERT INTO fx_role_menus(role_id,menu_id)
SELECT r.id,m.id FROM fx_roles r CROSS JOIN fx_menus m
WHERE r.code='finance' AND m.path IN ('/distribution','/distribution/reports','/distribution/clicks','/distribution/exports')
ON CONFLICT DO NOTHING;

-- +goose Down
DELETE FROM fx_role_menus WHERE menu_id IN (SELECT id FROM fx_menus WHERE path IN ('/distribution/customers','/distribution/customer-links','/distribution/channels','/distribution/retain','/system/telegram'));
DELETE FROM fx_menus WHERE path IN ('/distribution/customers','/distribution/customer-links','/distribution/channels','/distribution/retain','/system/telegram');
DROP TABLE IF EXISTS fx_telegram_outbox, fx_channel_stats_scripts, fx_channel_telegram_groups, fx_channel_customers, fx_relay_settings, fx_retain_targets, fx_promo_links, fx_entry_domains, fx_entry_ports, fx_customer_links, fx_customers;
