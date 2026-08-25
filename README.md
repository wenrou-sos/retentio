# Retentio —— 数据留存治理系统

Retentio 是一个可执行的留存治理控制平面，用于登记数据资产、定义留存策略、评估到期时间、在法定保留等例外约束下调度并执行清除，并全程保留审计轨迹。

本仓库是一个正确、无缺陷的 `standard` 档基线，面向可控的可靠性评测：它包含完整的可运行产品及其常规回归测试。

## 功能概览

- 登记数据资产，支持四级敏感度分类（公开 / 内部 / 机密 / 受限）与标签。
- 定义留存策略，支持“自创建起算 / 自最后访问起算”两种基准与优先级冲突消解。
- 依据策略计算到期时间，幂等生成清除任务。
- 法定保留可强制阻断清除，并在释放后自动重评估。
- 清除任务具备有上限的指数退避重试与手动重试。
- 全量审计事件，覆盖资产、策略、保留、清除等关键操作。

## 环境要求

- Go 1.24 或更高版本。
- 无需外部数据库服务：SQLite 通过纯 Go 的 `modernc.org/sqlite` 驱动嵌入，无需 CGO。

## 本地运行

```powershell
go mod download
go run ./cmd/retentio
```

服务默认监听 `127.0.0.1:8080`，启动后自动创建 `./data/retentio.db`、执行数据库迁移，并启动留存评估与清除执行的后台循环。

环境变量见 [.env.example](.env.example)。PowerShell 示例：

```powershell
$env:RETENTIO_ADDRESS = "127.0.0.1:8090"
$env:RETENTIO_DATABASE = ".\data\local.db"
go run ./cmd/retentio
```

默认配置对本地开发安全。生产部署时应仅通过受信任的反向代理暴露服务，因为 Retentio 有意不实现身份认证与角色体系。

## 核心工作流

1. 登记一件数据资产并指定分类与标签。
2. 创建一条留存策略（例如“内部数据保留 90 天”）。
3. 触发一次评估，系统将到期资产置为待清除并生成任务。
4. 后台调度器与执行器领取任务并完成清除。
5. 为某分类或标签创建法定保留，可即时阻断匹配资产的清除。

## HTTP API

| 方法 | 路径 | 说明 |
|------|------|------|
| GET | `/healthz` | 存活探针 |
| GET | `/readyz` | 就绪探针（数据库可写） |
| POST | `/api/v1/assets` | 登记资产 |
| GET | `/api/v1/assets` | 列表资产（`classification`、`status`、分页） |
| GET | `/api/v1/assets/{id}` | 获取资产 |
| PUT | `/api/v1/assets/{id}` | 修改资产 |
| POST | `/api/v1/policies` | 创建策略 |
| GET | `/api/v1/policies` | 列出策略 |
| GET | `/api/v1/policies/{id}` | 获取策略 |
| POST | `/api/v1/policies/{id}/disable` | 禁用策略 |
| POST | `/api/v1/legal-holds` | 创建法定保留 |
| GET | `/api/v1/legal-holds` | 列出法定保留 |
| POST | `/api/v1/legal-holds/{id}/release` | 释放法定保留 |
| POST | `/api/v1/evaluations` | 触发留存评估 |
| GET | `/api/v1/purge-jobs` | 列出清除任务 |
| POST | `/api/v1/purge-jobs/{id}/retry` | 手动重试失败任务 |
| GET | `/api/v1/audit` | 查询审计事件 |

示例：

```powershell
Invoke-RestMethod -Method Post -Uri http://127.0.0.1:8080/api/v1/assets `
  -ContentType application/json `
  -Body '{"name":"交易流水快照","classification":"confidential","tags":["finance"],"owner":"数据平台组"}'
```

## 架构

依赖方向始终指向内部的稳定领域层：

```text
httpapi ──▶ service ──▶ domain
   │           │
   └───────────┼──▶ store（SQLite 实现）
```

- `internal/domain`：实体、状态机、策略评估规则、领域错误。
- `internal/service`：应用用例与编排，定义持久化端口，实现评估、调度与执行循环。
- `internal/store`：SQLite 持久化、迁移与各实体仓库。
- `internal/httpapi`：JSON HTTP 传输层。
- `internal/config` 与 `internal/clock`：配置加载与可注入时钟。
- `cmd/retentio`：可执行入口，负责装配与优雅启停。

详细的领域建模、状态机、工作流与设计取舍见 [docs/project-design.md](docs/project-design.md)。

## 测试与校验

```powershell
go test ./... -count=1
go vet ./...
go build ./...
```

## 容器化

仓库提供多阶段 [Dockerfile](Dockerfile)，同时支持 x86 与 ARM 架构，不提交本地编译产物。
