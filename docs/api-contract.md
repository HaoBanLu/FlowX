# FlowX MVP API 契约

> 基础路径：管理 API `/api/v1`；公开入口按 Host + 端口 + 路径匹配推广链接，默认路径前缀 `/fx/`。
> 联盟 Offer、转化和 Postback 不在本期接口范围。

## 1. 通用约定

### 1.1 格式

- 请求和响应使用 UTF-8 JSON，文件下载除外。
- 字段使用 `snake_case`，时间使用 UTC RFC 3339。
- ID 使用 UUID 字符串；金额使用最多六位小数的字符串。
- 管理后台首版使用页码分页，默认 20、最大 200 条；高频明细必须同时限制时间范围，后续数据量达到深分页阈值时切换时间加 ID 游标。
- 当前已分页接口统一接受 `page`、`page_size`，返回 `data.items`、`data.page`、`data.page_size`、`data.total`；仅用于下拉选项的兼容调用可省略 `page` 并返回数组。大数据明细不得无限深翻，应使用时间和业务标识缩小范围。
- `GET /risk/events` 查询高风险点击，`POST /risk/events/{click_id}/review` 保存人工处置且保留原始证据。
- `PATCH /auth/profile` 修改当前用户显示名称；修改密码时必须同时提交当前密码和至少 12 位新密码。
- `GET /auth/sessions` 返回当前用户的有效登录会话，`DELETE /auth/sessions/others` 撤销除当前令牌外的其他会话。
- `PATCH /links/{id}` 修改允许透传参数、回退地址和有效期，每次更新递增配置版本。
- 每个响应返回 `X-Request-ID`。

成功响应：

```json
{
  "request_id": "0198...",
  "data": {}
}
```

列表响应：

```json
{
  "request_id": "0198...",
  "data": {
    "items": [],
    "next_cursor": "opaque-or-empty"
  }
}
```

错误响应：

```json
{
  "request_id": "0198...",
  "error": {
    "code": "validation_failed",
    "message": "请求参数不正确",
    "details": [{"field": "name", "reason": "required"}]
  }
}
```

### 1.2 状态码和错误码

| HTTP | 错误码 | 场景 |
|---:|---|---|
| 400 | `validation_failed` | 字段、格式或业务参数无效 |
| 401 | `unauthorized`、`signature_invalid` | 未登录或外部签名错误 |
| 403 | `forbidden` | 角色或数据范围不足 |
| 404 | `not_found` | 资源不存在或无权查看 |
| 409 | `conflict`、`idempotency_conflict`、`version_conflict` | 唯一键或版本冲突 |
| 410 | `link_expired` | 推广链接已过期 |
| 422 | `rule_invalid`、`attribution_failed` | 语法正确但无法处理 |
| 429 | `rate_limited` | 超过接口限制 |
| 500 | `internal_error` | 未分类服务错误 |
| 503 | `dependency_unavailable` | 必要依赖不可用 |

错误信息不得包含 SQL、堆栈、密钥或敏感参数。

## 2. 鉴权与签名

### 2.1 管理 API

- 使用 FlowX JWT 登录和服务端 RBAC；用户状态与角色在每次请求中复查。
- Header：`Authorization: Bearer <token>`。
- 后端同时校验角色、接口权限和资源数据范围。
- 批量创建、批量更新和导出要求 `Idempotency-Key`。

账户管理接口仅系统管理员可用：

| 方法 | 路径 | 说明 |
|---|---|---|
| `GET` | `/users` | 查询后台账户 |
| `POST` | `/users` | 创建账户 |
| `PATCH` | `/users/{id}` | 修改用户名、显示名称、角色，可选重置密码 |
| `POST` | `/users/{id}/status` | 启用、禁用或锁定账户 |
| `DELETE` | `/users/{id}` | 删除无业务引用的非当前账户；有关联时返回 `USER_IN_USE` |

### 2.2 广告主 Postback

Header：

```text
X-FlowX-Key-Id: adv_key_01
X-FlowX-Timestamp: 1786723200
X-FlowX-Nonce: random-unique-value
X-FlowX-Signature: hex-hmac-sha256
```

签名原文：

```text
HTTP_METHOD + "\n" + REQUEST_PATH + "\n" + TIMESTAMP + "\n" + NONCE + "\n" + SHA256_HEX(BODY)
```

使用广告主密钥计算 HMAC-SHA256。时间偏差默认不得超过 300 秒；`key_id + nonce` 保存 10 分钟防重放。密钥支持当前和上一把同时有效的平滑轮换。

## 3. 管理接口

### 3.1 客户、渠道与入口

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| POST/GET | `/customers` | admin/operator；财务可读列表 | 客户维护与分页 |
| PATCH | `/customers/{id}` | admin/operator | 修改客户 |
| POST | `/customers/{id}/status` | admin/operator | 启用前需有启用产品链接 |
| POST/GET | `/customer-links` | admin/operator | 客户产品链接 |
| PATCH | `/customer-links/{id}` | admin/operator | 修改产品链接 |
| POST | `/customer-links/{id}/health-check` | admin/operator | 检查可达性和 iframe |
| POST/GET | `/channels` | 写：admin/operator；读：按角色范围 | 渠道 |
| PATCH | `/channels/{id}` | admin/operator | 打开方式、来路、换链 |
| GET/PUT | `/channels/{id}/customers` | admin/operator | 客户允许名单，空表示全部 |
| GET/POST | `/channels/{id}/stats-scripts` | admin/operator | 统计脚本 |
| GET/POST | `/channels/{id}/telegram-groups` | admin/operator | Telegram 群 |
| POST | `/channels/{id}/rotate` | admin/operator | 立即换链 |
| POST/GET | `/entry-domains` | admin/operator | 入口域名池 |
| GET/POST | `/entry-ports` | admin/operator | 出链端口 |
| POST/GET | `/promo-links` | 写：admin/operator；读：含渠道自身 | 推广链接 |
| POST | `/promo-links/preview` | admin/operator | 批量预览 |
| POST | `/promo-links/quick-batch` | admin/operator | 同渠道同步生成 1–20 条并返回完整 URL |
| POST | `/promo-links/batch` | admin/operator | 批量生成任务 |
| POST | `/promo-links/{id}/status` | admin/operator | active/retained/disabled |
| GET/POST/PATCH | `/retain-targets` | admin/operator | 留存地址 |
| GET/PATCH | `/relay-settings` | admin/operator；Telegram 仅 admin 菜单 | 全局策略与机器人 |
| GET | `/telegram-outbox` | admin/operator | 发送记录 |
| POST | `/telegram-outbox/{id}/retry` | admin/operator | 失败补发 |
| GET | `/reports/overview` | 登录角色按渠道隔离 | 入口 PV、IP、计费 IP、收入 |
| GET | `/reports/trends` | 登录角色按渠道隔离 | 小时趋势 |
| GET | `/reports/clicks` | 登录角色按渠道隔离 | 访问明细；`customer_id`、`channel_id`（非渠道角色）、`visit_kind`、`device`、`overflow=1`、`click_id`/`visit_id`、`min_risk`、时间范围 |
| GET | `/trace/{visit_id}` | 登录角色按渠道隔离 | 单次访问 |

创建广告主示例：

```json
{
  "name": "示例广告主",
  "contact_name": "张三",
  "contact_value": "encrypted-by-server",
  "remark": ""
}
```

状态接口统一请求：`{"status":"active","reason":"审核通过"}`。

以下 3.2 至 3.5 为历史联盟接口说明，当前版本不再注册这些路由。

### 3.2 Offer 与推广地址

| 方法 | 路径 | 说明 |
|---|---|---|
| POST | `/offers` | 创建 Offer |
| GET | `/offers` | 按广告主、状态、名称筛选 |
| GET/PATCH | `/offers/{id}` | 详情/修改 |
| POST | `/offers/{id}/status` | 状态切换 |
| POST | `/offers/{id}/destinations` | 新增推广地址 |
| GET | `/offers/{id}/destinations` | 推广地址列表 |
| PATCH | `/destinations/{id}` | 修改地址、权重或限制 |
| POST | `/destinations/{id}/health-check` | 手动检查 |

Offer 创建请求：

```json
{
  "advertiser_id": "uuid",
  "name": "应用注册",
  "billing_type": "cpa",
  "revenue_amount": "25.000000",
  "default_cost_amount": "18.000000",
  "currency": "CNY",
  "daily_budget": "10000.000000",
  "daily_click_cap": 500000,
  "daily_conversion_cap": 20000,
  "attribution_window_hours": 720
}
```

### 3.3 链接与批量任务

| 方法 | 路径 | 说明 |
|---|---|---|
| POST | `/links` | 创建普通链接或 SmartLink |
| GET | `/links` | 游标列表 |
| GET/PATCH | `/links/{id}` | 详情/修改可编辑字段 |
| POST | `/links/{id}/status` | 启用/停用 |
| POST | `/links/batch` | 批量创建，返回 202 |
| PATCH | `/links/batch` | 批量启停或更换规则，返回 202 |
| GET | `/jobs/{job_id}` | 任务进度和结果摘要 |
| GET | `/jobs/{job_id}/result` | 下载结果 CSV |

单个链接请求：

```json
{
  "channel_id": "uuid",
  "link_type": "smart",
  "rule_set_id": "uuid",
  "domain_endpoint_id": "uuid",
  "expires_at": null,
  "allowed_params": ["source_click_id", "sub1", "sub2", "utm_source"]
}
```

批量请求必须包含 `Idempotency-Key`。相同调用方、接口、Key 和请求摘要返回相同 `job_id`；Key 相同但请求摘要不同返回 409。

### 3.4 RuleSet

| 方法 | 路径 | 说明 |
|---|---|---|
| POST | `/rule-sets` | 创建 RuleSet |
| GET | `/rule-sets` | 列表 |
| GET | `/rule-sets/{id}` | 当前信息及已发布版本 |
| POST | `/rule-sets/{id}/versions` | 创建草稿版本 |
| POST | `/rule-sets/{id}/test` | 无副作用测试 |
| POST | `/rule-sets/{id}/publish` | 发布指定版本 |

实现阶段生成 RuleSet JSON Schema，版本请求的 `config` 必须通过该 Schema。发布请求：

```json
{
  "version": 3,
  "expected_published_version": 2
}
```

版本冲突返回 409，不自动覆盖。

### 3.5 Postback 模板

| 方法 | 路径 | 说明 |
|---|---|---|
| POST | `/postback-templates` | 创建模板 |
| GET/PATCH | `/postback-templates/{id}` | 详情/修改 |
| POST | `/postback-templates/{id}/test` | 隔离测试，不入账 |
| POST | `/postback-templates/{id}/rotate-secret` | 轮换密钥 |

允许宏：`{click_id}`、`{source_click_id}`、`{offer_id}`、`{event_type}`、`{amount}`、`{payout}`、`{currency}`、`{status}`。未知宏拒绝保存。

### 3.6 报表、链路和导出

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/reports/summary` | 汇总指标 |
| GET | `/reports/clicks` | 点击明细 |
| GET | `/trace/{click_id}` | 点击全链路 |
| POST | `/exports` | 创建异步 CSV |
| GET | `/exports/{id}` | 状态和临时下载地址 |

报表参数：`from`、`to`、`timezone`、`channel_id`、`offer_id`、`link_id`、`destination_id`、`country`、`device_type`、`sub_id`、`granularity`。默认 24 小时，汇总最长 90 天，明细最长 7 天。

### 3.7 备份与恢复

| 方法 | 路径 | 说明 |
|---|---|---|
| GET/POST | `/backups` | 查询备份集/创建手动备份任务 |
| POST | `/backups/upload` | 上传 `.dump`，返回待后台校验的备份记录 |
| GET | `/backups/{id}/download` | 下载已完成并校验的备份 |
| POST | `/restores` | 创建待第二管理员审批的隔离恢复任务 |
| POST | `/restores/{id}/approve` | 第二管理员审批，发起人调用返回 403 |
| GET | `/restores` | 查询审批和隔离恢复结果；worker 自动执行已批准任务 |

备份、校验和恢复均为异步任务，创建接口必须携带 `Idempotency-Key`。下载接口返回 URL 和 `expires_at`，不通过应用服务器传输备份正文。恢复状态变化必须携带预期版本；生产审批、执行和切换要求 `backup_approver` 或对应独立权限并写入审计。

## 4. 公开接口

### 4.1 流量入口

`GET {scheme}://{host}:{port}{path}`

- 使用 Host、端口和路径在网关本地快照中查找推广链接。
- 默认路径为 `/{prefix}/{short_code}`，前缀默认 `fx`。
- 投放中链接按北京自然日 IP 次数选择客户，默认返回全屏 iframe HTML。
- 留存链接 302 到留存地址；无目标时返回平台安全页。
- 探测请求携带正确 `X-FlowX-Probe` 时不计入 PV/IP。
- 响应带 `Cache-Control: no-store`。

### 4.2 广告主转化（已移出本期）

`POST /postback/v1/conversions`

```json
{
  "click_id": "uuid",
  "advertiser_order_id": "order-001",
  "event_type": "purchase",
  "amount": "99.000000",
  "currency": "CNY",
  "status": "approved",
  "occurred_at": "2026-08-14T12:00:00Z"
}
```

响应：

- 首次接受：201，返回 `conversion_id` 和当前状态。
- 幂等重复：200，返回原 `conversion_id` 和 `idempotent_replay: true`。
- 点击尚未可查：202，状态 `pending_attribution`。
- 签名错误：401。
- 同一订单关键字段冲突：409。

## 5. 限流默认值

| 接口 | 默认限制 |
|---|---|
| 登录 | 单 IP 10 次/分钟，单账户连续失败锁定 15 分钟 |
| 管理读接口 | 单用户 600 次/分钟 |
| 管理写接口 | 单用户 120 次/分钟 |
| 批量任务 | 单用户同时运行 3 个 |
| 导出 | 单用户同时运行 2 个 |
| 广告主 Postback | 单 key 5,000 次/秒，可按合同调整 |
| 跳转 | 不做低固定全局限流；按 IP/链接异常规则保护 |

## 6. 契约变更

- `/api/v1` 内只允许兼容性新增可选字段。
- 删除、重命名、类型变化或语义变化进入 `/api/v2`。
- OpenAPI 文件、Go DTO、前端生成类型、测试和本文档必须同一变更提交。
