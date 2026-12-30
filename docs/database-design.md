# FlowX MVP 数据库与高性能建表设计

> 文档版本：2.0
> 适用架构：PostgreSQL + Valkey + Kafka + ClickHouse
> 更新时间：2026-12-30

## 0. 当前流量转发对象

本期配置保存在 PostgreSQL：`fx_customers`、`fx_customer_links`、`fx_channels`、`fx_entry_domains`、`fx_entry_ports`、`fx_promo_links`、`fx_retain_targets`、`fx_relay_settings`、`fx_channel_customers`、`fx_channel_telegram_groups`、`fx_channel_stats_scripts`、`fx_telegram_outbox`。

Valkey 键：`fx:ipday:{北京日期}:{ipHash}` 记录同一 IP 当天对各客户的入口次数；`fx:ipcap:{北京日期}:{customerID}` 记录客户当日计费 IP 数。

ClickHouse `visit_events` 保存真实打开和留存访问。热路径不查询 PostgreSQL 或 ClickHouse。原始 IP 不进入分析表。

下文保留历史联盟表结构说明，仅供迁移对照，不再作为当前交付模型。

## 1. 目标与边界

数据库设计必须同时满足：

- 跳转入口目标峰值 100,000 QPS。
- 跳转热路径不查询 PostgreSQL 和 ClickHouse。
- 点击事件可以批量、持续写入并按多维度分析。
- 转化可以通过 `click_id` 快速归因，即使事件尚未进入 ClickHouse。
- 配置、转化和 Postback 保持幂等、可审计、可恢复。
- 原始 IP、设备信号等敏感数据分级保存和按期限删除。

四个数据组件的职责不可混用：

| 组件 | 保存内容 | 不保存/不承担 |
|---|---|---|
| PostgreSQL | 业务主数据、配置、发布版本、转化当前状态、回传任务 | 海量点击明细 |
| Valkey | 已发布配置、短期归因、频控、Cap、预算预占 | 永久账本、唯一数据副本 |
| Kafka | 事件缓冲、削峰、重放 | 在线查询、业务主数据 |
| ClickHouse | 点击、路由、转化事件副本、聚合报表、归因索引 | 事务更新、权限和配置管理 |

## 2. 通用规范

### 2.1 标识与时间

- PostgreSQL 主键使用 UUIDv7；对外短码单独保存，不暴露内部主键。
- Kafka 和 ClickHouse 事件使用同一个 `event_id`，用于重试去重。
- 所有服务内部和数据库保存 UTC；PostgreSQL 使用 `timestamptz`，ClickHouse 使用 `DateTime64(3, 'UTC')`。
- 每张业务表包含 `created_at`、`updated_at`；软删除仅用于确有恢复需求的配置对象。
- 事件同时保存 `occurred_at` 和 `received_at`，不能用数据库写入时间替代业务发生时间。

### 2.2 金额与枚举

- PostgreSQL 金额使用 `numeric(20,6)`，币种使用 `char(3)`。
- ClickHouse 金额使用 `Decimal64(6)`。
- 数据库只保存稳定英文枚举值，如 `active`、`paused`、`approved`。
- API、Kafka 和数据库使用同一组枚举定义，禁止各服务自行创造别名。

### 2.3 索引原则

- 只为真实查询建立索引；每个新增索引必须在迁移注释中写明对应查询。
- PostgreSQL 外键的查询侧字段显式建立索引。
- 普通管理列表首版使用有上限的页码分页和稳定排序；高频事件明细必须限制时间范围，达到深分页阈值后使用时间加 ID 游标，禁止无界大偏移量 `OFFSET`。
- 状态过滤优先使用部分索引，例如只索引 `active` 数据。
- JSONB 只保存可变规则配置；高频筛选字段必须使用普通列。
- 上线前使用 `EXPLAIN (ANALYZE, BUFFERS)` 验证核心查询。

## 3. PostgreSQL 逻辑模型

身份、角色和菜单表使用简单外键关系；所有 FlowX 表统一使用 `fx_` 前缀，便于识别、迁移和备份验证。

### 3.1 广告主、渠道与端点

```sql
CREATE TABLE fx_advertisers (
    id uuid PRIMARY KEY,
    name varchar(160) NOT NULL,
    status varchar(20) NOT NULL CHECK (status IN ('active', 'disabled')),
    contact_name varchar(100),
    contact_value_encrypted bytea,
    remark text,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX idx_advertisers_status_name
    ON fx_advertisers (status, name, id);

CREATE TABLE fx_channels (
    id uuid PRIMARY KEY,
    name varchar(160) NOT NULL,
    status varchar(20) NOT NULL CHECK (status IN ('active', 'disabled')),
    login_user_id bigint,
    default_cost numeric(20,6) NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX idx_channels_status_name
    ON fx_channels (status, name, id);

CREATE TABLE fx_domain_endpoints (
    id uuid PRIMARY KEY,
    hostname varchar(253) NOT NULL,
    port integer NOT NULL CHECK (port BETWEEN 1 AND 65535),
    tls_enabled boolean NOT NULL DEFAULT true,
    status varchar(20) NOT NULL CHECK (status IN ('active', 'disabled', 'unhealthy')),
    certificate_expires_at timestamptz,
    last_checked_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (hostname, port)
);
```

联系人只保存业务必需字段；敏感联系方式进行应用层信封加密，不建立明文索引。

### 3.2 Offer 与推广地址

```sql
CREATE TABLE fx_offers (
    id uuid PRIMARY KEY,
    advertiser_id uuid NOT NULL REFERENCES fx_advertisers(id),
    name varchar(200) NOT NULL,
    status varchar(20) NOT NULL CHECK (status IN ('draft', 'active', 'paused', 'expired')),
    billing_type varchar(20) NOT NULL CHECK (billing_type IN ('cpc', 'cpa', 'cpl', 'cps', 'revshare')),
    revenue_amount numeric(20,6) NOT NULL DEFAULT 0,
    default_cost_amount numeric(20,6) NOT NULL DEFAULT 0,
    currency char(3) NOT NULL DEFAULT 'CNY',
    daily_budget numeric(20,6),
    daily_click_cap bigint,
    daily_conversion_cap bigint,
    attribution_window_hours integer NOT NULL DEFAULT 720 CHECK (attribution_window_hours > 0),
    starts_at timestamptz,
    ends_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CHECK (daily_budget IS NULL OR daily_budget >= 0),
    CHECK (daily_click_cap IS NULL OR daily_click_cap >= 0),
    CHECK (daily_conversion_cap IS NULL OR daily_conversion_cap >= 0)
);

CREATE INDEX idx_offers_advertiser_status
    ON fx_offers (advertiser_id, status, id);
CREATE INDEX idx_offers_active_period
    ON fx_offers (starts_at, ends_at, id) WHERE status = 'active';

CREATE TABLE fx_destinations (
    id uuid PRIMARY KEY,
    offer_id uuid NOT NULL REFERENCES fx_offers(id),
    name varchar(160) NOT NULL,
    target_url text NOT NULL,
    status varchar(20) NOT NULL CHECK (status IN ('active', 'disabled', 'unhealthy')),
    priority integer NOT NULL DEFAULT 100,
    weight integer NOT NULL DEFAULT 100 CHECK (weight > 0),
    geo_rules jsonb NOT NULL DEFAULT '{}'::jsonb,
    device_rules jsonb NOT NULL DEFAULT '{}'::jsonb,
    last_health_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX idx_destinations_offer_active
    ON fx_destinations (offer_id, priority, id) WHERE status = 'active';
```

目标 URL 在发布时完成协议、主机和参数宏校验，运行时不重新解析未经验证的配置。

### 3.3 规则、链接与发布版本

```sql
CREATE TABLE fx_rule_sets (
    id uuid PRIMARY KEY,
    name varchar(160) NOT NULL,
    status varchar(20) NOT NULL CHECK (status IN ('draft', 'active', 'disabled')),
    published_version integer,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE fx_rule_set_versions (
    rule_set_id uuid NOT NULL REFERENCES fx_rule_sets(id),
    version integer NOT NULL CHECK (version > 0),
    config jsonb NOT NULL,
    config_hash char(64) NOT NULL,
    status varchar(20) NOT NULL CHECK (status IN ('draft', 'published', 'superseded')),
    created_by bigint NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    published_at timestamptz,
    PRIMARY KEY (rule_set_id, version),
    UNIQUE (rule_set_id, config_hash)
);

CREATE TABLE fx_tracking_links (
    id uuid PRIMARY KEY,
    short_code varchar(24) NOT NULL,
    channel_id uuid NOT NULL REFERENCES fx_channels(id),
    link_type varchar(20) NOT NULL CHECK (link_type IN ('tracking', 'smart')),
    offer_id uuid REFERENCES fx_offers(id),
    rule_set_id uuid REFERENCES fx_rule_sets(id),
    domain_endpoint_id uuid NOT NULL REFERENCES fx_domain_endpoints(id),
    status varchar(20) NOT NULL CHECK (status IN ('active', 'disabled', 'expired')),
    allowed_params jsonb NOT NULL DEFAULT '[]'::jsonb,
    expires_at timestamptz,
    config_version integer NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (domain_endpoint_id, short_code),
    CHECK (
      (link_type = 'tracking' AND offer_id IS NOT NULL AND rule_set_id IS NULL) OR
      (link_type = 'smart' AND rule_set_id IS NOT NULL AND offer_id IS NULL)
    )
);

CREATE INDEX idx_links_channel_status_created
    ON fx_tracking_links (channel_id, status, created_at DESC, id);
CREATE INDEX idx_links_active_expiry
    ON fx_tracking_links (expires_at, id) WHERE status = 'active';
```

短码热路径通过 Valkey/本地快照查找。PostgreSQL 的唯一约束是最终防重保障，不作为跳转查询索引使用。

### 3.4 批量任务

```sql
CREATE TABLE fx_batch_jobs (
    id uuid PRIMARY KEY,
    job_type varchar(32) NOT NULL,
    idempotency_key varchar(128) NOT NULL,
    request_hash char(64) NOT NULL,
    status varchar(24) NOT NULL,
    total_count integer NOT NULL DEFAULT 0,
    success_count integer NOT NULL DEFAULT 0,
    failed_count integer NOT NULL DEFAULT 0,
    request_payload jsonb NOT NULL,
    error_summary jsonb,
    created_by bigint NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (created_by, job_type, idempotency_key)
);

CREATE INDEX idx_batch_jobs_creator_created
    ON fx_batch_jobs (created_by, created_at DESC, id);
```

单条任务结果采用独立表或导出文件保存，禁止把 100,000 条结果全部写入一个 JSONB 字段。

### 3.5 Postback、转化与归因

```sql
CREATE TABLE fx_postback_templates (
    id uuid PRIMARY KEY,
    owner_type varchar(20) NOT NULL CHECK (owner_type IN ('advertiser', 'channel')),
    owner_id uuid NOT NULL,
    direction varchar(20) NOT NULL CHECK (direction IN ('incoming', 'outgoing')),
    name varchar(160) NOT NULL,
    http_method varchar(8) NOT NULL CHECK (http_method IN ('GET', 'POST')),
    url_template text NOT NULL,
    parameter_mapping jsonb NOT NULL,
    secret_ciphertext bytea NOT NULL,
    status varchar(20) NOT NULL CHECK (status IN ('active', 'disabled')),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX idx_postback_templates_owner
    ON fx_postback_templates (owner_type, owner_id, status, id);

CREATE TABLE fx_conversions (
    id uuid PRIMARY KEY,
    advertiser_id uuid NOT NULL REFERENCES fx_advertisers(id),
    offer_id uuid,
    channel_id uuid,
    click_id uuid NOT NULL,
    source_click_id varchar(256),
    advertiser_order_id varchar(200) NOT NULL,
    event_type varchar(64) NOT NULL,
    status varchar(20) NOT NULL CHECK (status IN ('pending', 'approved', 'rejected', 'refunded')),
    amount numeric(20,6) NOT NULL DEFAULT 0,
    payout numeric(20,6) NOT NULL DEFAULT 0,
    currency char(3) NOT NULL DEFAULT 'CNY',
    occurred_at timestamptz NOT NULL,
    received_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (advertiser_id, advertiser_order_id, event_type)
);

CREATE INDEX idx_conversions_click
    ON fx_conversions (click_id, occurred_at DESC, id);
CREATE INDEX idx_conversions_channel_time
    ON fx_conversions (channel_id, occurred_at DESC, id);
CREATE INDEX idx_conversions_pending
    ON fx_conversions (received_at, id) WHERE status = 'pending';

CREATE TABLE fx_conversion_status_events (
    id uuid PRIMARY KEY,
    conversion_id uuid NOT NULL REFERENCES fx_conversions(id),
    from_status varchar(20),
    to_status varchar(20) NOT NULL,
    reason varchar(500),
    source varchar(32) NOT NULL,
    occurred_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX idx_conversion_status_history
    ON fx_conversion_status_events (conversion_id, occurred_at, id);
```

`fx_conversions` 保存当前状态，`fx_conversion_status_events` 保存不可覆盖的变化历史。

### 3.6 Postback 投递任务

```sql
CREATE TABLE fx_postback_deliveries (
    id uuid PRIMARY KEY,
    conversion_id uuid NOT NULL REFERENCES fx_conversions(id),
    template_id uuid NOT NULL REFERENCES fx_postback_templates(id),
    idempotency_key varchar(160) NOT NULL UNIQUE,
    status varchar(20) NOT NULL CHECK (status IN ('queued', 'running', 'succeeded', 'failed')),
    attempt_count smallint NOT NULL DEFAULT 0,
    next_attempt_at timestamptz,
    last_http_status integer,
    last_error varchar(1000),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX idx_postback_delivery_queue
    ON fx_postback_deliveries (next_attempt_at, id)
    WHERE status IN ('queued', 'failed');
```

消费者使用 `FOR UPDATE SKIP LOCKED` 并发领取任务；HTTP 请求和数据库事务分开，避免长事务占用连接。

### 3.7 备份与恢复元数据

备份文件不写入 PostgreSQL，只保存任务、校验摘要、受控卷文件名和审计关系。文件名不能由前端直接提交，由服务端按备份 ID 生成。

```sql
CREATE TABLE fx_backup_policies (
  id uuid PRIMARY KEY,
  environment varchar(32) NOT NULL,
  source_type varchar(32) NOT NULL,
  schedule_cron varchar(64) NOT NULL,
  timezone varchar(64) NOT NULL,
  retain_valid_sets smallint NOT NULL DEFAULT 3 CHECK (retain_valid_sets >= 1),
  repository_id uuid NOT NULL,
  enabled boolean NOT NULL DEFAULT true,
  version bigint NOT NULL DEFAULT 1,
  updated_at timestamptz NOT NULL,
  UNIQUE (environment, source_type)
);

CREATE TABLE fx_backup_sets (
  id uuid PRIMARY KEY,
  environment varchar(32) NOT NULL,
  source_type varchar(32) NOT NULL,
  backup_type varchar(24) NOT NULL,
  parent_backup_id uuid NULL REFERENCES fx_backup_sets(id),
  engine_version varchar(64) NOT NULL,
  object_key varchar(512) NOT NULL UNIQUE,
  size_bytes bigint NOT NULL DEFAULT 0 CHECK (size_bytes >= 0),
  sha256 char(64),
  status varchar(24) NOT NULL,
  verified_at timestamptz,
  pinned_at timestamptz,
  retention_hold_reason text,
  created_at timestamptz NOT NULL,
  completed_at timestamptz
);
CREATE INDEX idx_backup_sets_retention
  ON fx_backup_sets (environment, source_type, completed_at DESC)
  WHERE status = 'completed' AND verified_at IS NOT NULL;

CREATE TABLE fx_restore_jobs (
  id uuid PRIMARY KEY,
  backup_set_id uuid NOT NULL REFERENCES fx_backup_sets(id),
  target_environment varchar(32) NOT NULL,
  target_time timestamptz,
  status varchar(24) NOT NULL,
  requested_by uuid NOT NULL,
  approved_by uuid,
  approved_at timestamptz,
  protective_backup_id uuid REFERENCES fx_backup_sets(id),
  expected_version bigint NOT NULL DEFAULT 1,
  validation_summary jsonb,
  requested_at timestamptz NOT NULL,
  completed_at timestamptz,
  CHECK (approved_by IS NULL OR approved_by <> requested_by)
);
CREATE INDEX idx_restore_jobs_environment_status
  ON fx_restore_jobs (target_environment, status, requested_at DESC);
```

生产环境 `retain_valid_sets >= 3` 由服务层和数据库触发器共同保证。备份任务明细复用统一任务表；审批、下载、删除、切换和回滚写不可变操作审计。自动清理使用 `(environment, source_type, completed_at DESC)` 的部分索引定位有效集合，并在事务内加环境级 advisory lock，防止备份、固定和清理并发冲突。

## 4. 点击归因双层索引

### 4.1 Valkey 热归因

跳转时同步写入精简记录：

```text
Key:   attr:{click_id}
Value: channel_id, offer_id, link_id, source_click_id, clicked_at
TTL:   默认 72 小时，可配置
```

记录只包含归因必需字段。转化到达时优先查询 Valkey，以处理“刚点击立即转化”的情况。

### 4.2 ClickHouse 持久归因索引

同一个点击事件写入分析表和按 `click_id` 排序的归因表：

```sql
CREATE TABLE click_attribution_index
(
    click_id UUID,
    event_time DateTime64(3, 'UTC'),
    channel_id UUID,
    offer_id UUID,
    link_id UUID,
    destination_id UUID,
    source_click_id String,
    anonymous_subject_id FixedString(32),
    config_version UInt32,
    event_id UUID
)
ENGINE = MergeTree
PARTITION BY toYYYYMM(event_time)
ORDER BY (click_id)
TTL event_time + INTERVAL 90 DAY DELETE
SETTINGS index_granularity = 8192;
```

转化归因顺序：Valkey → ClickHouse `click_attribution_index` → `pending` 延迟重试。绝不因为分析链路短暂延迟直接丢弃转化。

## 5. ClickHouse 表设计

### 5.1 点击事实表

```sql
CREATE TABLE click_events
(
    event_id UUID,
    event_date Date MATERIALIZED toDate(event_time),
    event_time DateTime64(3, 'UTC'),
    received_at DateTime64(3, 'UTC'),
    request_id UUID,
    click_id UUID,
    channel_id UUID,
    offer_id UUID,
    link_id UUID,
    destination_id UUID,
    source_click_id String,
    anonymous_subject_id FixedString(32),
    session_id FixedString(32),
    ip_hash FixedString(32),
    ip_ciphertext String CODEC(ZSTD(3)),
    country FixedString(2),
    province LowCardinality(String),
    city LowCardinality(String),
    asn UInt32,
    isp LowCardinality(String),
    network_type LowCardinality(String),
    device_type LowCardinality(String),
    os LowCardinality(String),
    browser LowCardinality(String),
    referer_domain LowCardinality(String),
    sub1 String,
    sub2 String,
    sub3 String,
    sub4 String,
    sub5 String,
    risk_score UInt8,
    revenue Decimal64(6),
    cost Decimal64(6),
    config_version UInt32,
    redirect_status UInt16,
    latency_ms UInt32
)
ENGINE = MergeTree
PARTITION BY toYYYYMM(event_time)
ORDER BY (event_date, channel_id, offer_id, link_id, event_time, click_id)
TTL event_time + INTERVAL 90 DAY DELETE
SETTINGS index_granularity = 8192;
```

设计说明：

- 月分区避免产生过多小分区。
- `LowCardinality` 用于重复率高的字符串维度。
- 没有 Offer 或推广地址的 Trafficback 使用全零 UUID，避免 Nullable 字段进入 MergeTree 排序键。
- 不保存完整目标 URL 和完整 Referer，只保存目标 ID、必要参数和 Referer 域名。
- 原始 IP 密文单独列并使用更高压缩；普通报表不读取该列。
- ClickHouse 原始明细留存必须按实际容量和法务结论配置；第一版不内置冷归档。

### 5.2 其他事件表

- `routing_events`：候选、剔除原因、规则版本、Stream、选择器和最终目标。
- `trafficback_events`：原链接、原因、深度和最终兜底地址 ID。
- `conversion_events`：转化状态变化的追加事件。
- `postback_events`：每次回传尝试和响应摘要。
- `destination_health_events`：健康检查状态、HTTP 状态、延迟和错误类别。

这些表统一：

- 使用 `MergeTree` 和月分区。
- 按主要时间、主体 ID、事件 ID 排序。
- 事件不可原地修改；状态变化写新事件。
- 响应体、URL 参数和错误信息写入前必须脱敏并限制长度。

### 5.3 聚合表

通过物化视图写入 `stats_minute` 和 `stats_hour`，聚合键只包含 MVP 报表维度：

- 时间桶
- channel_id
- offer_id
- link_id
- destination_id
- country
- device_type

聚合指标：请求、点击、UV 近似值、转化、收入、成本、利润、风险点击和 Trafficback。

后台默认查询小时聚合；当天实时大盘查询分钟聚合；只有明细页才查询事实表。

## 6. Kafka 设计

| Topic | 分区键 | 初始生产分区 | 保留建议 |
|---|---|---:|---|
| `traffic.events.v1` | click_id | 48 | 72 小时 |
| `conversion.events.v1` | click_id | 24 | 7 天 |
| `postback.events.v1` | channel_id | 12 | 7 天 |
| `config.events.v1` | resource_id | 6 | 7 天 |

生产集群使用 3 Broker、复制因子 3、`min.insync.replicas=2`、生产者 `acks=all`。具体分区数必须通过真实事件大小和消费吞吐压测确认；上线后只增不减。

流量事件禁止按 `link_id` 直接分区：单个热点链接可能达到数万 QPS，会把全部事件压到一个分区。正常请求合并为一个紧凑 `traffic.decision` 主事件并按 `click_id` 分散；消费者仍可按 `link_id` 聚合查询。

消费者要求：

- `event_id` 幂等。
- 批量写 ClickHouse，每批 10,000–50,000 行或最多等待 1 秒。
- 反序列化或字段校验失败进入死信 Topic，不阻塞整个分区。
- 消费位点只在目标写入成功后提交。
- 每批使用由 Topic、分区和 offset 范围生成的确定 dedup token，避免写入成功但位点提交失败造成整批重复。

## 7. Valkey Key 设计

| Key 模式 | 内容 | TTL/策略 |
|---|---|---|
| `link:{host}:{port}:{code}` | 已发布链接快照 | 发布替换，不主动淘汰 |
| `ruleset:{id}:{version}` | 已编译规则快照 | 保留当前及最近两版 |
| `attr:{click_id}` | 热归因记录 | 默认 72 小时 |
| `freq:{link_id}:{subject}:{window}` | 频控计数 | 窗口结束后自动过期 |
| `cap:{offer_id}:{date}` | 点击/转化 Cap | 日期结束后保留 2 天 |
| `budget:{offer_id}:{date}` | 预算预占与确认 | 日期结束后保留 2 天 |
| `seen:{ruleset_id}:{subject}` | 最近访问目标集合 | 防重复窗口 |
| `idem:{scope}:{key}` | 幂等结果摘要 | 按业务配置 |

- 生产实例使用 `noeviction`，达到内存水位时告警并拒绝不可安全写入的流量。
- 多 key 原子操作必须使用相同 hash tag 或 Lua 脚本。
- 不在 Valkey 保存大 JSON、完整访问日志和永久配置历史。
- Cap 和预算定期与 Kafka/ClickHouse 事实核对，差异写审计记录。
- 大流量 Offer 默认使用有界配额租约，网关批量获取后本地扣减；严格 Offer 才逐请求执行原子脚本。租约大小和在线网关数共同限定最大超量。
- 手动/自动分配权重在网关本地执行，禁止每个请求更新一个全局比例热 key。

## 8. 高性能查询约束

- 跳转：本地快照 O(1) 查链接和规则，Valkey 执行有限次批量/Lua 操作。
- 转化：PostgreSQL 唯一约束保证订单幂等；Valkey/ClickHouse 查归因。
- 列表：首版页码分页仅用于受控后台查询；深分页使用 `(created_at, id)` 游标，ClickHouse 明细必须先缩小时间范围。
- `fx_auth_sessions` 保存可撤销的后台登录会话元数据；`fx_conversions.link_id` 冗余归因链接，避免汇总报表跨 PostgreSQL 与 ClickHouse 在线关联。
- 报表：默认查聚合表，限制最长时间范围和分组维度。
- 链路：ClickHouse 精确查询 `click_attribution_index` 后，再按 `click_id` 查询相关事件。
- 导出：异步任务分批读取，不在 HTTP 请求内生成大文件。
- 后台搜索：名称使用前缀或精确搜索；禁止默认执行全字段 `%keyword%`。

## 9. 迁移与变更规则

- PostgreSQL 与 ClickHouse 的 Goose 迁移是数据库结构初始化和后续升级的唯一事实来源，不额外维护容易与迁移漂移的 `init.sql`。
- 新环境通过从版本 0 顺序执行全部迁移完成初始化；已有环境只执行尚未应用的迁移。因此新增或修改表、字段、索引、约束、视图及必要基础数据时，必须新增对应数据库的迁移文件。
- PostgreSQL 和 ClickHouse 迁移分别编号，使用 Goose 管理。
- 生产禁止 AutoMigrate。
- 迁移优先采用“新增列/表 → 双写或回填 → 切读 → 删除旧字段”的兼容方式。
- 大表增加默认值、修改排序键、全表 UPDATE/DELETE 必须先在等效数据量环境演练。
- ClickHouse 排序键变化通过新表和交换表完成，不原地重写生产大表。
- 每个迁移提供向前脚本、风险说明和验证查询；不可安全回滚时明确写出恢复方案。
- Jenkins 使用与应用同一 Git SHA 构建的独立 migrator 镜像，在新应用启动前执行一次迁移；应用容器没有执行迁移的权限。
- CI 同时测试空库全量迁移和上一发布版本升级；已进入共享环境的迁移文件永久只读。
- 开发完成数据库变更前必须验证两条路径：当前开发库执行增量升级成功，以及临时空库执行全量迁移成功。两者任一失败都不得提交或部署。
- 迁移遵循 Expand/Contract，删列、改类型和大规模数据回填不能与依赖旧结构的应用发布放在同一步。

## 10. 容量验证

上线前必须实测：

- 平均和最大 Kafka 事件大小。
- 10k、50k、100k QPS 下的生产延迟、积压和磁盘增长。
- 每请求全部 Kafka 事件的总编码字节，不以单条事件大小代替。
- ClickHouse 批量写入吞吐、合并压力和查询 p95/p99。
- Valkey 单次规则执行的命令数、Lua 延迟和内存增长。
- 72 小时热归因记录的真实内存占用。
- PostgreSQL 转化峰值、连接池和幂等冲突比例。
- 14/30 天 ClickHouse 热明细、90 天冷归档及聚合数据的存储成本。

100,000 QPS 是峰值能力，不等于每天持续满载。容量预算必须同时记录峰值 QPS、平均 QPS、峰值持续时间、事件字节数和保留天数。

容量计算与压测阶梯见 [《性能、容量与稳定性基线》](performance-capacity.md)。
