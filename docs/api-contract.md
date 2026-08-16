# FlowX MVP API 契约

> 基础路径：管理 API `/api/v1`；公开跳转 `/r`；广告主回传 `/postback/v1`。
> 本文是文档阶段的接口基线；实现接口时再生成 OpenAPI 契约和前端类型。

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

### 3.1 广告主与渠道

| 方法 | 路径 | 权限 | 说明 |
|---|---|---|---|
| POST | `/advertisers` | admin/operator | 创建广告主 |
| GET | `/advertisers` | admin/operator/finance | 游标列表 |
| GET | `/advertisers/{id}` | admin/operator/finance | 详情 |
| PATCH | `/advertisers/{id}` | admin/operator | 修改基础信息 |
| POST | `/advertisers/{id}/status` | admin/operator | 启用/停用 |
| POST | `/channels` | admin/operator | 创建渠道 |
| GET | `/channels` | 按角色范围 | 列表 |
| GET | `/channels/{id}` | 按角色范围 | 详情 |
| PATCH | `/channels/{id}` | admin/operator | 修改 |
| POST | `/channels/{id}/status` | admin/operator | 启用/停用 |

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

### 4.1 跳转

`GET /r/{short_code}`

- 使用 Host 和实际监听端口共同确定域名端点。
- 接受链接配置白名单内参数，未知参数不透传。
- 成功返回 302；必须保留方法的特殊目标才使用 307。
- 链接不存在、停用、过期或无安全目标时返回平台安全页，而不是暴露内部错误。
- 响应带 `Cache-Control: no-store`、`X-Request-ID`。

### 4.2 广告主转化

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
