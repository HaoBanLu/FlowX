# FlowX

FlowX 是面向客户、流量渠道和平台运营方的流量转发系统。当前版本只交付流量转发：渠道入口、按日 IP 次数分配客户产品链接、留存换链和访问统计。

## 文档导航

| 文档 | 用途 |
|---|---|
| [产品需求](docs/product-requirements.md) | MVP 范围、角色、功能和验收 |
| [技术架构](docs/technical-architecture.md) | 技术栈、服务、目录、规则和 Docker |
| [数据库设计](docs/database-design.md) | PostgreSQL、Valkey、Kafka、ClickHouse |
| [API 契约](docs/api-contract.md) | REST、签名、错误码和幂等 |
| [事件契约](docs/event-contracts.md) | Kafka Topic、Schema、兼容和幂等 |
| [后台页面](docs/admin-ui.md) | 菜单、页面字段和核心操作流程 |
| [配置说明](docs/configuration.md) | 环境变量、默认值、密钥和代理 |
| [Docker 部署](docs/deployment.md) | 开发、热更新、生产发布和恢复 |
| [测试方案](docs/test-plan.md) | 功能、压测、故障和安全测试 |
| [性能与容量](docs/performance-capacity.md) | 热路径、容量公式、热点治理、部署档位和稳定性 |
| [安全与隐私](docs/security-privacy.md) | 威胁模型、加密、SSRF 和留存 |
| [决策记录](docs/decisions.md) | 已锁定默认值和上线前确认项 |
| [开发进度](TODO.md) | 唯一任务和状态来源 |
| [Jenkinsfile](Jenkinsfile) | CI、镜像构建、迁移、部署审批和冒烟流程 |

API、事件与规则的当前设计统一记录在 `docs/`。OpenAPI 和 JSON Schema 在对应开发任务开始后生成，避免文档阶段维护重复契约。

## 开发规则

Codex 使用根目录 `AGENTS.md`；Cursor 同时使用 `.cursor/rules/*.mdc` 的作用域规则。后端、前端和文档各自有模块级 `AGENTS.md`。开发状态统一更新到 `TODO.md`，不要在其他文档维护第二份进度。
