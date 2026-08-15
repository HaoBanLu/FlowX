-- +goose Up
CREATE TABLE fx_advertisers (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(), name varchar(160) NOT NULL,
 status varchar(20) NOT NULL DEFAULT 'active' CHECK(status IN('active','disabled')),
 contact_name varchar(100), contact_value_encrypted bytea, remark text,
 created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX idx_advertisers_status_name ON fx_advertisers(status,name,id);

CREATE TABLE fx_channels (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(), name varchar(160) NOT NULL,
 status varchar(20) NOT NULL DEFAULT 'active' CHECK(status IN('active','disabled')),
 login_user_id uuid REFERENCES fx_users(id), default_cost numeric(20,6) NOT NULL DEFAULT 0 CHECK(default_cost>=0),
 created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX idx_channels_status_name ON fx_channels(status,name,id);

CREATE TABLE fx_domain_endpoints (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(), hostname varchar(253) NOT NULL,
 port integer NOT NULL CHECK(port BETWEEN 1 AND 65535), tls_enabled boolean NOT NULL DEFAULT true,
 status varchar(20) NOT NULL DEFAULT 'active' CHECK(status IN('active','disabled','unhealthy')),
 certificate_expires_at timestamptz,last_checked_at timestamptz,
 created_at timestamptz NOT NULL DEFAULT now(),updated_at timestamptz NOT NULL DEFAULT now(),UNIQUE(hostname,port)
);

CREATE TABLE fx_offers (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),advertiser_id uuid NOT NULL REFERENCES fx_advertisers(id),name varchar(200) NOT NULL,
 status varchar(20) NOT NULL DEFAULT 'draft' CHECK(status IN('draft','active','paused','expired')),
 billing_type varchar(20) NOT NULL CHECK(billing_type IN('cpc','cpa','cpl','cps','revshare')),
 revenue_amount numeric(20,6) NOT NULL DEFAULT 0 CHECK(revenue_amount>=0),default_cost_amount numeric(20,6) NOT NULL DEFAULT 0 CHECK(default_cost_amount>=0),
 currency char(3) NOT NULL DEFAULT 'CNY',daily_budget numeric(20,6) CHECK(daily_budget IS NULL OR daily_budget>=0),
 daily_click_cap bigint CHECK(daily_click_cap IS NULL OR daily_click_cap>=0),daily_conversion_cap bigint CHECK(daily_conversion_cap IS NULL OR daily_conversion_cap>=0),
 attribution_window_hours integer NOT NULL DEFAULT 720 CHECK(attribution_window_hours>0),starts_at timestamptz,ends_at timestamptz,
 created_at timestamptz NOT NULL DEFAULT now(),updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX idx_offers_advertiser_status ON fx_offers(advertiser_id,status,id);
CREATE INDEX idx_offers_active_period ON fx_offers(starts_at,ends_at,id) WHERE status='active';

CREATE TABLE fx_destinations (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),offer_id uuid NOT NULL REFERENCES fx_offers(id),name varchar(160) NOT NULL,target_url text NOT NULL,
 status varchar(20) NOT NULL DEFAULT 'active' CHECK(status IN('active','disabled','unhealthy')),priority integer NOT NULL DEFAULT 100,
 weight integer NOT NULL DEFAULT 100 CHECK(weight>0),geo_rules jsonb NOT NULL DEFAULT '{}',device_rules jsonb NOT NULL DEFAULT '{}',
 last_health_at timestamptz,created_at timestamptz NOT NULL DEFAULT now(),updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX idx_destinations_offer_active ON fx_destinations(offer_id,priority,id) WHERE status='active';

CREATE TABLE fx_rule_sets (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),name varchar(160) NOT NULL,status varchar(20) NOT NULL DEFAULT 'draft' CHECK(status IN('draft','active','disabled')),
 published_version integer,created_at timestamptz NOT NULL DEFAULT now(),updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE fx_rule_set_versions (
 rule_set_id uuid NOT NULL REFERENCES fx_rule_sets(id),version integer NOT NULL CHECK(version>0),config jsonb NOT NULL,config_hash char(64) NOT NULL,
 status varchar(20) NOT NULL CHECK(status IN('draft','published','superseded')),created_by uuid NOT NULL REFERENCES fx_users(id),
 created_at timestamptz NOT NULL DEFAULT now(),published_at timestamptz,PRIMARY KEY(rule_set_id,version),UNIQUE(rule_set_id,config_hash)
);

CREATE TABLE fx_tracking_links (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),short_code varchar(24) NOT NULL,channel_id uuid NOT NULL REFERENCES fx_channels(id),
 link_type varchar(20) NOT NULL CHECK(link_type IN('tracking','smart')),offer_id uuid REFERENCES fx_offers(id),rule_set_id uuid REFERENCES fx_rule_sets(id),
 domain_endpoint_id uuid NOT NULL REFERENCES fx_domain_endpoints(id),status varchar(20) NOT NULL DEFAULT 'active' CHECK(status IN('active','disabled','expired')),
 allowed_params jsonb NOT NULL DEFAULT '[]',expires_at timestamptz,config_version integer NOT NULL DEFAULT 1,
 created_at timestamptz NOT NULL DEFAULT now(),updated_at timestamptz NOT NULL DEFAULT now(),UNIQUE(domain_endpoint_id,short_code),
 CHECK((link_type='tracking' AND offer_id IS NOT NULL AND rule_set_id IS NULL) OR(link_type='smart' AND rule_set_id IS NOT NULL AND offer_id IS NULL))
);
CREATE INDEX idx_links_channel_status_created ON fx_tracking_links(channel_id,status,created_at DESC,id);
CREATE INDEX idx_links_active_expiry ON fx_tracking_links(expires_at,id) WHERE status='active';

CREATE TABLE fx_jobs (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),job_type varchar(40) NOT NULL,idempotency_key varchar(128) NOT NULL,request_hash char(64) NOT NULL,
 status varchar(24) NOT NULL CHECK(status IN('queued','running','succeeded','partially_succeeded','failed','cancelled')),
 total_count integer NOT NULL DEFAULT 0,success_count integer NOT NULL DEFAULT 0,failed_count integer NOT NULL DEFAULT 0,
 request_payload jsonb NOT NULL DEFAULT '{}',error_summary jsonb,result_object_key varchar(512),created_by uuid NOT NULL REFERENCES fx_users(id),
 created_at timestamptz NOT NULL DEFAULT now(),updated_at timestamptz NOT NULL DEFAULT now(),expires_at timestamptz,
 UNIQUE(created_by,job_type,idempotency_key)
);
CREATE INDEX idx_jobs_creator_created ON fx_jobs(created_by,created_at DESC,id);
CREATE INDEX idx_jobs_queue ON fx_jobs(created_at,id) WHERE status='queued';

CREATE TABLE fx_postback_templates (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),owner_type varchar(20) NOT NULL CHECK(owner_type IN('advertiser','channel')),owner_id uuid NOT NULL,
 direction varchar(20) NOT NULL CHECK(direction IN('incoming','outgoing')),name varchar(160) NOT NULL,http_method varchar(8) NOT NULL CHECK(http_method IN('GET','POST')),
 url_template text NOT NULL,parameter_mapping jsonb NOT NULL DEFAULT '{}',secret_ciphertext bytea NOT NULL,status varchar(20) NOT NULL DEFAULT 'active' CHECK(status IN('active','disabled')),
 created_at timestamptz NOT NULL DEFAULT now(),updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX idx_postback_templates_owner ON fx_postback_templates(owner_type,owner_id,status,id);

CREATE TABLE fx_conversions (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),advertiser_id uuid NOT NULL REFERENCES fx_advertisers(id),offer_id uuid REFERENCES fx_offers(id),channel_id uuid REFERENCES fx_channels(id),
 click_id uuid NOT NULL,source_click_id varchar(256),advertiser_order_id varchar(200) NOT NULL,event_type varchar(64) NOT NULL,
 status varchar(20) NOT NULL DEFAULT 'pending' CHECK(status IN('pending','approved','rejected','refunded')),
 amount numeric(20,6) NOT NULL DEFAULT 0,payout numeric(20,6) NOT NULL DEFAULT 0,currency char(3) NOT NULL DEFAULT 'CNY',
 occurred_at timestamptz NOT NULL,received_at timestamptz NOT NULL DEFAULT now(),updated_at timestamptz NOT NULL DEFAULT now(),UNIQUE(advertiser_id,advertiser_order_id,event_type)
);
CREATE INDEX idx_conversions_click ON fx_conversions(click_id,occurred_at DESC,id);
CREATE INDEX idx_conversions_channel_time ON fx_conversions(channel_id,occurred_at DESC,id);
CREATE INDEX idx_conversions_pending ON fx_conversions(received_at,id) WHERE status='pending';

CREATE TABLE fx_conversion_status_events (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),conversion_id uuid NOT NULL REFERENCES fx_conversions(id),from_status varchar(20),to_status varchar(20) NOT NULL,
 reason varchar(500),source varchar(32) NOT NULL,occurred_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX idx_conversion_status_history ON fx_conversion_status_events(conversion_id,occurred_at,id);

CREATE TABLE fx_postback_deliveries (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),conversion_id uuid NOT NULL REFERENCES fx_conversions(id),template_id uuid NOT NULL REFERENCES fx_postback_templates(id),
 idempotency_key varchar(160) NOT NULL UNIQUE,status varchar(20) NOT NULL DEFAULT 'queued' CHECK(status IN('queued','running','succeeded','failed')),
 attempt_count smallint NOT NULL DEFAULT 0,next_attempt_at timestamptz,last_http_status integer,last_error varchar(1000),
 created_at timestamptz NOT NULL DEFAULT now(),updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX idx_postback_delivery_queue ON fx_postback_deliveries(next_attempt_at,id) WHERE status IN('queued','failed');

CREATE TABLE fx_risk_lists (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),list_type varchar(16) NOT NULL CHECK(list_type IN('black','white')),subject_type varchar(24) NOT NULL,
 subject_value_hash bytea NOT NULL,scope_type varchar(24) NOT NULL DEFAULT 'global',scope_id uuid,reason varchar(500),expires_at timestamptz,
 created_by uuid NOT NULL REFERENCES fx_users(id),created_at timestamptz NOT NULL DEFAULT now(),UNIQUE(list_type,subject_type,subject_value_hash,scope_type,scope_id)
);
CREATE INDEX idx_risk_lists_lookup ON fx_risk_lists(subject_type,subject_value_hash,list_type,expires_at);

CREATE TABLE fx_config_publications (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),resource_type varchar(32) NOT NULL,resource_id uuid NOT NULL,version bigint NOT NULL,
 config_hash char(64) NOT NULL,status varchar(20) NOT NULL,created_by uuid NOT NULL REFERENCES fx_users(id),created_at timestamptz NOT NULL DEFAULT now(),UNIQUE(resource_type,resource_id,version)
);

-- +goose Down
DROP TABLE IF EXISTS fx_config_publications,fx_risk_lists,fx_postback_deliveries,fx_conversion_status_events,fx_conversions,fx_postback_templates,fx_jobs,fx_tracking_links,fx_rule_set_versions,fx_rule_sets,fx_destinations,fx_offers,fx_domain_endpoints,fx_channels,fx_advertisers CASCADE;
