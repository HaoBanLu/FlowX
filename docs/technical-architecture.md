# FlowX 第一版技术架构

## 1. 选型结论

| 层 | 选型 | 用途 |
|---|---|---|
| 管理前端 | Art Design Pro v3.0.2、Vue 3.5、TypeScript 6.0、Vite 8（Rolldown）、Element Plus 2.14、Pinia 4、Vue Router 5 | 成熟后台壳层、可切换菜单布局、主题、带页面缓存的标签页和业务页懒加载 |
| 管理 API | Go 1.26、Gin、pgx | 低依赖的 JSON API、JWT/RBAC、事务业务 |
| 转发网关 | Go 1.26、Gin | Host+端口+路径快照、Valkey 日 IP 次数、iframe/跳转/留存 |
| 事件消费者 | Go、franz-go、ClickHouse Go Driver | Kafka 批消费、死信、ClickHouse 批写 |
| 事务库 | PostgreSQL 18 | 用户、客户、渠道、入口、任务、审计 |
| 热状态 | Valkey 9 | 北京自然日 IP 次数、日 IP 上限和频控 |
| 事件流 | Kafka 4.1 | 削峰、解耦、重放和消费者故障隔离 |
| 分析库 | ClickHouse 25.8 | 访问与留存明细、转发报表 |
| 入口 | Nginx | 管理后台、管理 API 和流量入口反向代理 |
| 迁移 | Goose | PostgreSQL 与 ClickHouse 独立顺序迁移 |
| 交付 | Docker Compose、Jenkins | 本地热更新、生产镜像、迁移和冒烟 |

管理后台固定借鉴 Art Design Pro v3.0.2（commit `d224dd4504e23cdf230b242a7f78eb089efdbee5`）的布局与交互，保留 MIT License，只移植 FlowX 需要的侧栏、顶部一级菜单（混合布局）、面包屑、多标签页、主题、响应式布局和公共页面能力，不携带演示业务、国际化、商城、聊天或装饰功能。业务 API 与服务端 RBAC 仍由 FlowX 控制；未引入 GORM、Casbin 或后台代码生成器。

前端版本说明：TypeScript 暂固定在 6.0.x。TypeScript 7 已发布，但 `typescript-eslint` 8.x 的对等依赖要求 `<6.1.0`，升级会让 ESLint 类型规则失效；待 `typescript-eslint` 支持后再升级，期间不降低 `vue-tsc` 的检查强度。接口响应类型集中在 `frontend/admin-web/src/api/types.ts`，ESLint 禁止显式 `any`。浏览器端不保存访问令牌，完全依赖后端下发的 `HttpOnly` Cookie。

## 2. 工程边界

```text
FlowX/
├─ backend/
│  ├─ cmd/                 # 五个可执行程序和 seed
│  ├─ internal/            # 网关、管理 API、消费者、规则和优化实现
│  ├─ pkg/                 # 稳定的共享基础包
│  ├─ migrations/          # postgres/ 与 clickhouse/
│  ├─ contracts/           # OpenAPI、事件 Schema、错误码
│  └─ build/               # 生产 Dockerfile
├─ frontend/
│  └─ admin-web/           # Vue 管理后台
├─ deploy/                 # Compose、Nginx、监控、压测、发布脚本
├─ docs/                   # 产品、技术、数据、安全和运维文档
├─ AGENTS.md               # Codex 根规则
├─ .cursor/rules/          # Cursor 分域规则
├─ Jenkinsfile
└─ TODO.md
```

第一版是模块化单仓库，不拆大量微服务。生产运行五个 Go 进程：`control-api`、`traffic-gateway`、`event-worker`、`backup-worker` 和按需退出的 `migrator`。

## 3. 请求与事件链路

```text
访问者 → Nginx → traffic-gateway
                    ├─ 本地不可变 Link/RuleSet 快照
                    ├─ Valkey Lua：频控、预算、点击/转化 Cap
                    ├─ Kafka 异步 traffic event
                    └─ 302/安全 Fallback

Kafka → event-worker → ClickHouse 明细/聚合/归因索引

广告主 → control-api 转化入口
          ├─ HMAC/nonce/订单去重
          ├─ Valkey → ClickHouse → pending 归因
          ├─ PostgreSQL 转化事实
          └─ 渠道 Postback + Kafka 事件
```

网关每 5 秒从 PostgreSQL/Valkey控制面刷新配置到本地快照，但单次跳转热路径不查询 PostgreSQL 或 ClickHouse。配置发布使用不可变版本和原子替换；失败时保留最后有效快照。

## 4. 并发与可靠性

- 网关无状态，可水平增加副本；短码与配置在本地读取。
- 每次请求最多一次 Valkey Lua 原子配额调用，避免跨多条命令竞态。
- Kafka traffic key 使用 `click_id`，不让大渠道或热点链接集中到单分区。
- Kafka 客户端异步批量发送；回调记录最终失败。第一版没有磁盘 WAL，Kafka 长故障时不承诺事件零丢失。
- consumer 累积批次写入 ClickHouse，成功后手工提交位点；不可解析事件进入 `.dlq`。
- ClickHouse 只处理追加分析，不进入业务事务；PostgreSQL 使用约束保证订单、短码、任务幂等。
- 工作台概览和趋势接口按用户数据范围与筛选条件在 control-api 进程内缓存 15 秒，同一时刻的相同查询只执行一次；查询失败不缓存。这两个汇总数字最多比明细晚 15 秒；点击明细和转化列表不缓存。
- 外部目标和 Postback 使用 DNS 重绑定防护、私网阻断、固定超时、受控重试。

性能目标和已测结果见 [performance-capacity.md](performance-capacity.md)。

## 5. 数据职责

- PostgreSQL：唯一事务事实来源，保存用户/RBAC、广告主、渠道、Offer、目标、链接、规则版本、转化、Postback 配置、任务、备份元数据和审计。
- Valkey：可过期或可重建的热状态；`noeviction`，Lua 使用分散键执行频控和配额。
- Kafka：交通、转化、Postback 和配置事件；消费者可重放。
- ClickHouse：事件明细、风险原因、分钟/小时聚合和 `click_id` 持久归因索引。

详细表、索引和分区见 [database-design.md](database-design.md)，事件字段见 [event-contracts.md](event-contracts.md)。

## 6. 安全设计

- 密码使用 Argon2id；JWT 登录后每次请求复查用户状态和角色。
- 生产 JWT secret 与数据加密 key 必须独立、至少 32 字节，并支持 `_FILE` 注入。
- Postback secret 用 AES-GCM 信封加密；常规日志不输出密钥或完整敏感 URL。
- 网关只信任配置 CIDR 内代理的转发头；分析库保存 HMAC IP 标识而非原始 IP。
- 渠道数据范围在 SQL 和接口层强制执行；敏感操作进入审计。
- 备份恢复需要不同管理员批准，只恢复到隔离数据库。

## 7. 开发与发布

- `deploy/compose.dev.yml` 启动 PostgreSQL、Valkey、Kafka、ClickHouse、三个在线 Go 服务、backup-worker、Vue 和 Nginx。
- Go 使用 Air 轮询热更新，Vue 使用 Vite HMR；依赖放在 Docker volume，源代码按后端/前端总目录挂载。
- 生产镜像使用多阶段构建；Go 在线服务使用 distroless 非 root 镜像，backup-worker 基于 PostgreSQL 官方镜像取得标准工具。
- Jenkins 先执行静态检查和测试，再构建六个 Git SHA 镜像。部署脚本先运行 PostgreSQL、ClickHouse 向上迁移，再启动服务并执行健康冒烟。
- 生产迁移只向前；结构变化使用 Expand/Contract，不自动 down。

环境变量和 Secret 规则见 [configuration.md](configuration.md)，操作步骤见 [deployment.md](deployment.md)。

## 8. 第一版不采用

Kubernetes、服务网格、配置中心、GORM、Casbin、在线机器学习、浏览器侵入式指纹、Cassandra/ScyllaDB、本机磁盘 WAL、对象存储归档、pgBackRest/PITR 和 ClickHouse 全量灾备不进入第一版。是否引入必须以真实容量、故障和维护成本为依据。
