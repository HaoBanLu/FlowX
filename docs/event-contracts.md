# FlowX MVP 事件契约

> 本文是文档阶段的事件基线；实现生产者和消费者时再生成对应 JSON Schema。

## 1. 通用事件信封

所有正常事件包含：

| 字段 | 说明 |
|---|---|
| `event_id` | UUIDv7，全局唯一；消费者幂等键 |
| `event_type` | 带版本的稳定名称，如 `traffic.click.v1` |
| `schema_version` | 当前为 `1` |
| `occurred_at` | 业务发生时间，UTC RFC 3339 |
| `received_at` | 生产服务接收/生成时间 |
| `request_id` | HTTP 或内部操作链路 ID |
| `click_id` | 点击及下游事件关联键，配置事件可为空 |
| `producer` | `control-api`、`traffic-gateway`、`event-worker` |
| `data_classification` | `internal`、`sensitive`、`restricted` |
| `payload` | 对应事件载荷 |

## 2. Topic 与事件

| Topic | 分区键 | 事件类型 |
|---|---|---|
| `traffic.events.v1` | `click_id` | `traffic.decision.v1`、`traffic.trafficback.v1` |
| `conversion.events.v1` | `click_id` | `conversion.received.v1`、`conversion.status_changed.v1`、`conversion.attributed.v1` |
| `postback.events.v1` | `channel_id` | `postback.queued.v1`、`postback.attempted.v1`、`postback.succeeded.v1`、`postback.failed.v1` |
| `config.events.v1` | `resource_id` | `config.published.v1`、`config.disabled.v1` |

每个正常 Topic 对应一个 `.dlq` Topic。实现阶段为死信事件生成独立 Schema。

## 3. 生产与消费规则

- 生产者使用 `acks=all`；发送超时后允许重试并复用同一 `event_id`。
- 消费者先校验 `event_type` 和 `schema_version`，再校验对应 JSON Schema。
- 可重试依赖错误不进入死信，由消费者退避重试且不提交位点。
- 解码、Schema 或不支持版本错误进入死信，随后提交原 Topic 位点。
- ClickHouse 批次成功写入后才提交 Kafka 位点。
- PostgreSQL 副作用通过业务唯一键和 `event_id` 双重幂等。
- 日志不得输出 `ip_ciphertext`、签名密钥或完整 Postback URL。

## 4. 兼容性

同一主版本允许：

- 新增非必填字段。
- 扩展消费者明确声明可忽略的枚举。
- 放宽不影响安全和语义的长度限制。

同一主版本禁止：

- 删除或重命名字段。
- 改变字段类型、单位、时区或含义。
- 把可选字段改为必填。
- 改变分区键。

发生不兼容变化时创建 `.v2` 事件类型和 Topic 版本；生产者双写、消费者迁移完成后再停止 v1。

## 5. 幂等和顺序

- 点击事实以 `event_id` 去重，`click_id` 作为业务关联键。
- 转化以 `(advertiser_id, advertiser_order_id, conversion_type)` 唯一。
- Postback 投递以 `delivery_id`/`idempotency_key` 唯一。
- 配置以 `(resource_type, resource_id, version)` 唯一。
- 仅保证同一分区键内顺序；消费者必须允许不同键乱序。
- 状态事件携带 `previous_status`，发现非法跃迁时拒绝副作用并告警。

## 6. 实现期 Schema

开始实现生产者和消费者时，为通用信封、流量、转化、Postback、配置和死信六类事件生成 JSON Schema，并加入兼容性测试。文档阶段不保存重复的机器文件。
