# FlowX MVP Docker 开发与部署

## 1. 开发环境

### 1.1 前置条件

- Docker Engine/Desktop
- Docker Compose 2.22+
- Git
- 至少 8 CPU、16 GB 内存、50 GB 可用磁盘；ClickHouse/Kafka 同时运行推荐 24 GB 内存。

主机不需要安装 Go、Node、PostgreSQL 或 Kafka。

### 1.2 启动流程

```text
复制 .env.example 为 .env
填写仅用于本地的密码和密钥
make dev
make migrate-up
make seed
```

`make dev` 等价于使用 `deploy/compose.dev.yml` 启动并开启 Compose Watch。

### 1.3 开发服务与端口

| 服务 | 容器端口 | 默认主机端口 | 对外暴露 |
|---|---:|---:|---|
| Nginx 管理入口 | 80/443 | 8080/8443 | 是 |
| Nginx 流量入口 | 81 | 8088 | 是 |
| admin-web | 5173 | 不直接暴露 | 否 |
| control-api | 8080 | 不直接暴露 | 否 |
| traffic-gateway | 8080 | 不直接暴露 | 否 |
| event-worker | 8080 | 不直接暴露 | 否 |
| PostgreSQL | 5432 | 15432 | 仅本机 `127.0.0.1` |
| Valkey | 6379 | 16379 | 仅本机 `127.0.0.1` |
| Kafka | 9092 | 19092 | 仅本机 `127.0.0.1` |
| ClickHouse HTTP | 8123 | 18123 | 仅本机 `127.0.0.1` |

端口可以通过 `.env` 覆盖，生产数据库端口不得暴露公网。开发环境的数据库、缓存、队列以及 `ops` 配置下的 Prometheus、Grafana 只监听 `127.0.0.1`，局域网和其他机器无法连接；只有 Nginx 入口对外。

### 1.4 热更新

- Vue/TypeScript：Compose Watch 同步源文件，Vite HMR 更新浏览器。HMR 通过 Nginx 端口（`FLOWX_HTTP_PORT`）连接，改端口后无需再改前端配置。
- Windows 和 macOS 上源码目录以挂载方式进入容器，容器收不到文件变更通知，必须保持 `FLOWX_VITE_POLLING=1` 让 Vite 轮询源码；Linux 原生文件系统可设为 `0` 降低 CPU 占用。轮询会排除 `.pnpm-store`、`dist`、`test-results`、`playwright-report`；源码目录下若残留大量生成文件（例如旧的 `frontend/admin-web/.pnpm-store`），轮询会占满文件读取，页面 HTML 需要等待数十秒，应直接删除。
- Go：air 每 2 秒轮询挂载源码，只在 `.go` 文件内容真正变化时重建，`_test.go` 改动不重启服务。机器内存紧张时挂载目录偶尔读取失败，按内容比对可避免服务被无故重启。
- 前端声明文件 `src/auto-imports.d.ts`、`src/components.d.ts` 只由开发服务器生成，`pnpm build` 不再写入，可与开发服务器同时运行。
- 开发环境 Kafka 健康检查要启动 Java 命令行工具，机器负载高时需要 8 秒以上，因此超时设为 30 秒；超时过短会让 Kafka 一直被判为不健康，依赖它的 Nginx 和后端服务无法启动，表现为管理后台端口拒绝连接。
- pnpm 依赖仓库放在 `admin_node_modules` 卷内（`/workspace/node_modules/.pnpm-store`），不要放回源码挂载目录，否则安装会慢几十倍。国内网络可在 `.env` 设置 `FLOWX_NPM_REGISTRY=https://registry.npmmirror.com`。从旧版本升级时如遇 `ERR_PNPM_UNEXPECTED_STORE`，先停止 `admin-web` 并删除 `flowx-dev_admin_node_modules` 卷再启动。
- 开发模式首次打开页面需要 Vite 编译和预构建依赖，机器负载高时可能持续数十秒到数分钟；Nginx 的前端代理读取超时为 300 秒，避免首次加载出现 504。Element Plus 样式和 ECharts 已在 `optimizeDeps.include` 中预构建，进入新页面不再触发整页重载；`server.warmup` 会在开发服务启动后后台预编译全部页面，首次点击菜单无需等待编译。
- Go：Compose Watch 同步源文件，Air 重新编译并重启单个服务。
- `go.mod`、`go.sum`、`package.json`、锁文件变化：重建对应镜像。
- Nginx 配置变化：同步并重启 Nginx。
- SQL 迁移变化：不自动运行，开发者显式执行 `make migrate-up`。

## 2. Docker 镜像

每个应用使用独立多阶段 Dockerfile：

```text
builder: 固定版本 Go/Node 镜像，下载依赖并构建
runtime: 最小运行镜像，仅复制二进制/静态文件/CA 证书
```

生产运行要求：

- 非 root 用户。
- 只读根文件系统；只给临时目录和本机分段 WAL 独立可写卷。
- 固定镜像版本和摘要，禁止 `latest`。
- 健康检查 `/health/live`、`/health/ready`。
- 捕获 SIGTERM，30 秒内优雅退出。
- JSON 日志输出 stdout/stderr，由 Docker 轮转。

## 3. 生产 Compose

`deploy/compose.prod.yml` 用于单节点应用部署和试运营辅助，不把多主机高可用伪装成一个 Compose 工程。生产推荐：

- Nginx：2 实例或由云负载均衡替代。
- `traffic-gateway`：至少 2 实例。
- `control-api`、`event-worker`：至少 2 实例或一主一备运行能力。
- PostgreSQL：主库 + 热备，定期基础备份和 WAL 归档。
- Valkey：主从 + Sentinel；容量增长后切换 Cluster。
- Kafka：3 Broker，复制因子 3。
- ClickHouse：试运营可单副本加备份；99.99% 档必须双副本、Keeper 和跨故障域验证。

Docker Compose 适用于单机或少量固定节点。跨多台机器时由外部负载均衡分发应用流量，数据库按各自高可用方式部署，不能依赖 Compose 自身提供跨主机编排。

可用性档位：

- 开发：单机 Compose，无可用性承诺。
- 试运营：至少 2 个网关、PostgreSQL 主备、Valkey 主从、3 Kafka Broker、ClickHouse 备份，目标 99.9%。
- 高可用：至少 3 个跨故障域网关、应用双实例、Valkey 3 主 3 从、Kafka 3+、ClickHouse 双副本和对象存储；完成故障演练后才可声明 99.99%。

详细拓扑、热路径和容量计算见 [《性能、容量与稳定性基线》](performance-capacity.md)。

## 4. 发布流程

1. CI 完成测试、迁移检查和镜像构建。
2. 镜像推送并生成不可变版本号和摘要。
3. 在预发布环境执行兼容性迁移和冒烟测试。
4. 生产备份并确认回滚点。
5. 执行只增不破坏的数据库迁移。
6. 启动新应用容器，等待 readiness 通过。
7. Nginx/LB 切换新实例并观察错误率、延迟和 Kafka 积压。
8. 停止旧实例；保留旧镜像直到观察期结束。

禁止在应用启动时自动运行生产迁移。

### 4.1 Jenkins Pipeline

仓库根目录 [`Jenkinsfile`](../Jenkinsfile) 使用 Declarative Pipeline，并作为唯一流水线定义。流水线阶段固定为：

```text
Checkout → Preflight → Test → Build Images → Push Images
         → Production Approval → Deploy/Migrate → Smoke Test
```

- Jenkins Agent 使用 Linux 且安装 Docker/Compose；应用构建和运行环境仍由 Dockerfile 固定。
- `TARGET_ENV=none` 只验证、测试和构建；`staging`、`production` 才推送和部署。
- 镜像使用 Git commit 短 SHA 作为不可变标签，不使用 `latest` 部署。
- 生产发布需要 `flowx-production-approvers` 审批组确认；同一环境禁止两个发布并发执行。
- Registry 密码和 SSH 私钥只存 Jenkins Credentials。流水线只引用 credential ID，不把密码写入 Groovy 字符串、参数、日志或仓库。
- 部署主机固定使用 `/opt/flowx` 发布目录和 `/etc/flowx/flowx.env`；生产 Secret 不从源码仓库复制。
- Jenkins 只通过受限部署账户调用版本化 `deploy-release.sh`；该账户不能获得交互式 root Shell。

Jenkins 必要插件：Pipeline、Declarative Pipeline、Credentials Binding、SSH Agent、AnsiColor。Docker Pipeline 插件不是本 Jenkinsfile 的强依赖，因为构建使用 Docker CLI；如以后改用 `agent { docker ... }` 才引入。

Jenkins 需要配置：

| 名称 | 类型 | 用途 |
|---|---|---|
| `flowx-registry` | Username/Password | 推送私有镜像 |
| `flowx-staging-deploy` | SSH Private Key | 预发布受限部署账户 |
| `flowx-production-deploy` | SSH Private Key | 生产受限部署账户 |
| `FLOWX_REGISTRY` | Folder/Global environment | 镜像仓库命名空间 |
| `FLOWX_STAGING_HOST/URL` | Folder environment | 预发布主机和冒烟地址 |
| `FLOWX_PRODUCTION_HOST/URL` | Folder environment | 生产主机和冒烟地址 |

当前 Jenkinsfile 是工程契约；`FX-001`～`FX-008` 完成 Dockerfile、Compose、Makefile 和发布脚本后才可真正执行部署。

### 4.2 数据库迁移方案

采用 Goose 的版本化 migration job，不在开发机手工修改生产库，也不在应用启动时迁移：

```text
本地创建迁移 SQL
  → 本地空库执行 up
  → CI 从空库执行全部迁移并检查状态
  → 构建与应用同版本的 migrator 镜像
  → 生产备份和迁移预检
  → 单独运行一次 PostgreSQL/ClickHouse migration job
  → 部署兼容新旧结构的应用
  → 冒烟验证
```

迁移文件最终放置在：

```text
backend/migrations/postgres/00001_init.sql
backend/migrations/clickhouse/00001_init.sql
backend/cmd/migrator/
```

规则：

- 开发阶段可使用时间戳创建迁移；合入主分支前整理为只增不改的顺序号。已在共享环境执行的迁移文件不得修改、改名或复用版本号。
- PostgreSQL 和 ClickHouse 分别维护版本表、目录和连接凭据，不能用一个成功状态掩盖另一个失败。
- migrator 镜像只包含固定版本 Goose、数据库驱动和迁移文件；运行后退出，不常驻、不对外开放端口。
- 每个环境同一时刻只允许一个 migration job。Goose 版本表之外，再使用 PostgreSQL advisory lock/部署锁避免两个 Jenkins Job 并发迁移。
- CI 必须验证“空库全量 up”和“上一发布版本数据库 → 当前版本 up”；可逆迁移再验证 down/up，生产流水线不自动执行 down。
- 大表索引使用 `CREATE INDEX CONCURRENTLY` 等非阻塞方案，并单独设置超时；需要长时间回填的数据迁移拆为可恢复后台任务。
- 生产迁移采用 Expand/Contract：先增加兼容字段/表并部署双读写，再回填、切换读取，至少跨一个稳定版本后才删除旧结构。
- 迁移失败立即停止应用发布，保留旧应用继续运行；优先修复迁移并向前推进。生产流水线不自动执行 down。
- ClickHouse 排序键、分区键或大表结构变更使用新表 → 分批回填 → 校验 → 原子交换，不直接重写在线大表。

Goose 官方提供 `up`、`status`、`version`、`up-to` 和 `down` 等命令，并建议开发使用时间戳、生产使用顺序版本；FlowX 采用其 SQL 迁移和版本表能力，不自行实现迁移器。[Goose 官方文档](https://pressly.github.io/goose/)

## 5. 备份和恢复

第一版只内置 PostgreSQL 备份：`backup-worker` 使用固定参数执行 `pg_dump --format=custom`，随后用 `pg_restore --list` 校验。生产环境每日自动执行，默认保留最近 3 个有效自动备份；失败、手动和恢复保护备份不占自动保留名额。

管理员可以下载或上传 `.dump`。服务端限制大小、重新生成文件名、计算 SHA-256，并在校验完成前禁止恢复。恢复由不同的两名管理员发起和批准；worker 先创建保护备份，再恢复到名称受控的隔离数据库，校验核心表后停在 `ready_to_switch`，不会覆盖当前生产库。

备份目录应挂载到独立受控存储，并由基础设施再复制到异机。ClickHouse 灾备、对象存储和 PostgreSQL PITR 是规模化生产阶段的独立基础设施项目，第一版不声称已经提供。

## 6. 上线检查

- `.env` 不在镜像和版本库。
- 所有默认密码已替换，JWT 与数据密钥长度合格。
- TLS、域名、备案记录和可信代理正确。
- 管理后台不直接暴露内部数据库和调试接口。
- 迁移状态、备份、磁盘水位、时间同步正常。
- Prometheus 抓取、Grafana 面板和后台告警正常。
- 完成点击、转化、Postback 和 Trafficback 冒烟测试。
