# FlowX MVP 配置说明

## 1. 配置优先级

配置按以下顺序覆盖：安全默认值 < 配置文件 < 环境变量 < 启动参数。生产只使用环境变量或只读 Secret 文件注入敏感值。

所有配置启动时完成类型和范围校验；未知配置项记录警告，缺少必要项直接拒绝启动。

## 2. 环境划分

| 环境 | 用途 | 特点 |
|---|---|---|
| `development` | 本机开发 | Compose Watch、Air、Vite HMR、单节点基础设施 |
| `test` | 自动化测试 | 隔离数据库、确定性时间和短 TTL |
| `staging` | 上线前验证 | 生产同构、脱敏测试数据 |
| `production` | 正式业务 | 不可变镜像、TLS、备份、监控、禁止调试端点 |

## 3. 必要配置组

- 应用：环境、服务名、监听地址、日志级别、优雅退出时间。
- PostgreSQL：DSN、连接池上限、空闲连接、连接生命周期。
- Valkey：地址、用户名、密码、TLS、池大小、超时。
- Kafka：Broker、客户端 ID、Topic、acks、压缩、批量与超时。
- ClickHouse：地址、数据库、用户、密码、批量大小和刷新间隔。控制面连接池默认最多 20 个连接、10 个空闲连接，可在 DSN 中用 `max_open_conns`、`max_idle_conns` 覆盖。
- 安全：JWT 密钥、数据加密主密钥、可信代理 CIDR、CORS Origin。
- 流量：安全页 URL、Trafficback 深度、热归因 TTL、事件本地队列容量。
- 外部 HTTP：Postback 超时、重试次数、健康检查超时和私网阻断。
- 备份：本地受控目录、每日执行开关和有效自动备份保留数量。

## 4. 默认值

| 配置 | 默认值 |
|---|---|
| `FLOWX_HTTP_READ_HEADER_TIMEOUT` | `2s` |
| `FLOWX_HTTP_IDLE_TIMEOUT` | `60s` |
| `FLOWX_SHUTDOWN_TIMEOUT` | `30s` |
| 管理后台 JWT 有效期 | `30d`；未勾选“保持登录”时关闭浏览器即清除 |
| `FLOWX_ATTRIBUTION_HOT_TTL` | `72h` |
| `FLOWX_TRAFFICBACK_MAX_DEPTH` | `2` |
| `FLOWX_POSTBACK_TIMEOUT` | `3s` |
| `FLOWX_POSTBACK_MAX_ATTEMPTS` | `3` |
| `FLOWX_CLICKHOUSE_BATCH_ROWS` | `20000` |
| `FLOWX_CLICKHOUSE_FLUSH_INTERVAL` | `1s` |
| `FLOWX_RULE_MAX_STREAMS` | `100` |
| `FLOWX_RULE_MAX_CONDITIONS` | `20` |
| `FLOWX_BATCH_LINK_MAX_ITEMS` | `100000` |
| `FLOWX_RAW_EVENT_RETENTION_DAYS` | `90`（上线前由法务确认） |
| `FLOWX_BACKUP_DIR` | `/backups` |
| `FLOWX_BACKUP_RETAIN` | `3` |
| `FLOWX_TRAFFIC_PORT` | `8088` |
| `FLOWX_PROBE_TOKEN` | 空；探测请求携带匹配的 `X-FlowX-Probe` 时不计 PV/IP |

## 5. 密钥规则

- 实现工程骨架时生成 `.env.example`，其中只允许占位值。
- 生产 JWT、数据加密和 Postback 密钥必须来自密码管理系统或只读 Secret。
- 密钥启动日志只能输出是否配置和 key ID，不能输出值。
- 数据加密主密钥至少 32 字节，使用 key ID 支持轮换。
- 开发、测试、预发布和生产不得复用密钥。
- 生产备份卷只能由管理 API 和 backup-worker 访问，并由基础设施做异机加密复制。

## 6. 可信代理

`FLOWX_TRUSTED_PROXY_CIDRS` 必须精确填写 Nginx/LB 网络。为空时只相信 TCP 对端 IP；禁止配置 `0.0.0.0/0`。只有可信代理来源的 `Forwarded`/`X-Forwarded-For` 才参与真实 IP 解析。
