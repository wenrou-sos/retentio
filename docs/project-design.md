# 数据留存治理系统（Retentio）设计文档

## 1. 问题、用户与非目标

### 问题

组织在长期运行中会积累大量按不同生命周期管理的数据资产（数据库快照、备份归档、用户导出、日志、上传文件等）。不同数据对应不同的合规与业务留存要求：例如交易记录需要保留若干年，而临时日志只允许保留几十天。若缺少统一的留存治理，数据要么被过早删除造成合规风险，要么长期滞留造成存储成本与隐私风险。

本系统“Retentio”提供一套可执行的留存治理能力：登记数据资产、定义留存策略、评估到期时间、在法定保留等例外约束下调度并执行清除，并全程保留审计轨迹。

### 目标用户

- 数据合规负责人：定义并维护留存策略，处理法定保留请求。
- 数据平台运维工程师：登记数据资产，观察到期评估与清除任务执行情况。
- 审计人员：查询数据资产的留存决策与清除历史，以满足审计要求。

### 非目标

- 不做真实的数据物理删除或加密擦除；系统的“清除”是对资产状态的业务判定与任务执行，具体存储介质上的销毁由外部执行器完成（系统通过回调/任务状态记录对外交接）。
- 不做用户身份认证与角色权限体系；部署时应置于受信任的反向代理之后。
- 不做多租户隔离；一个实例对应一个组织的数据域。
- 不做对资产内容本身的内容扫描或分类推断；分类由登记方显式提供。

## 2. 业务实体与不变量

### 数据资产（DataAsset）

- `ID`：唯一标识。
- `Name`：资产名称，非空。
- `Classification`：分类，取值 `public`、`internal`、`confidential`、`restricted`，敏感度递增。
- `Tags`：标签集合，用于策略与法定保留的匹配。
- `Owner`：负责团队或负责人，非空。
- `CreatedAt`：资产创建时间。
- `LastAccessedAt`：最后一次访问时间，用于“自最后访问起算”的留存规则。
- `Status`：`active` / `retained` / `purge_approved` / `purged`。
- `Version`：乐观并发版本号。

### 留存策略（RetentionPolicy）

- `ID`、`Name`、`Selector`（由分类与标签组成的匹配条件）、`Retention`（保留时长）、`Basis`（`since_creation` 或 `since_last_access` 的起算基准）、`Priority`（整数，越大越优先）、`Status`（`active` / `disabled`）、`Default`（是否为缺省兜底策略）。
- 同一资产可被多条策略匹配，生效策略取优先级最高且处于 `active` 的策略；若均不匹配，则视为“无策略”，默认不自动清除（除非存在缺省策略）。

### 法定保留（LegalHold）

- `ID`、`Name`、`Selector`、`Reason`、`Status`（`active` / `released`）、`PlacedAt`、`ReleasedAt`。
- 法定保留是对“清除”的强制阻断：匹配到任一 `active` 法定保留的资产，无论留存策略如何，都不得被清除。

### 清除任务（PurgeJob）

- `ID`、`AssetID`、`PolicyID`（触发策略）、`DueAt`（到期依据时间）、`Status`、`Attempts`、`MaxAttempts`、`NextAttemptAt`、`LastError`、`IdempotencyKey`、`CreatedAt`、`UpdatedAt`。
- `Status`：`pending` / `scheduled` / `running` / `completed` / `failed` / `cancelled`。

### 审计事件（AuditEvent）

- `ID`、`Action`、`Subject`、`TargetType`、`TargetID`、`Details`（JSON）、`At`。

### 不变量

1. 资产在存在任一 `active` 法定保留时必须处于 `retained`，绝不能被清除。
2. 清除任务执行前必须重新校验资产是否仍处于 `purge_approved` 且无活跃法定保留，防止“竞态清除”。
3. 留存时长为正数；分类必须是合法枚举；选择器至少包含分类或一个标签。
4. 策略评估具备幂等性：同一资产在同一到期判定批次内，只允许生成一条未完结的清除任务。
5. 资产状态只能沿合法路径迁移，非法迁移返回领域错误。

## 3. 端到端工作流

### 工作流 A：登记资产并评估留存

1. 通过 `POST /api/v1/assets` 登记资产，校验分类、名称、所有者。
2. 资产初始状态为 `active`。
3. 触发评估：系统按资产的分类与标签匹配生效策略，计算到期时间。
4. 若当前时间已超过到期时间且无法定保留，资产迁移为 `purge_approved` 并生成待处理清除任务。
5. 评估过程写入审计事件。

### 工作流 B：策略优先级与禁用后的重评估

1. 创建多条匹配范围重叠的策略，优先级不同。
2. 评估时选取优先级最高的 `active` 策略。
3. 禁用某条策略后，重新评估受影响的资产，确保生效策略切换正确。
4. 无任何匹配策略的资产不进入清除流程（除非缺省策略存在）。

### 工作流 C：法定保留阻断清除

1. 为某分类或标签创建 `active` 法定保留。
2. 匹配的 `purge_approved` 资产迁移为 `retained`，其未完结清除任务被取消。
3. 释放法定保留后，重新评估；若仍到期，资产迁移回 `purge_approved`。

### 工作流 D：清除任务调度、执行与重试

1. 调度器（reconciler）周期扫描 `pending` 任务，将到期任务置为 `scheduled` 并写入执行时间。
2. 执行器（executor）领取 `scheduled` 任务，置为 `running`，执行前复核资产状态与法定保留。
3. 成功：资产迁移为 `purged`，任务 `completed`，记录审计。
4. 失败：尝试次数 +1；若未达上限，计算退避时间后回到 `scheduled`；达上限则 `failed` 终态并记录错误。

### 工作流 E：审计查询

1. 通过 `GET /api/v1/audit` 按时间范围或目标查询审计事件，用于合规举证。

## 4. 状态转换与失败行为

### 数据资产状态机

```
active ──保留到期──▶ purge_approved ──执行成功──▶ purged
  ▲                       │
  │                       │ 法定保留生效
  └────── 法定保留释放 ◀──┘
active ──法定保留生效──▶ retained ──保留仍到期且释放──▶ purge_approved
```

非法迁移（例如从 `purged` 回到其它状态、未到期却批准清除）必须被拒绝并返回明确错误。

### 清除任务状态机与失败

```
pending ──调度──▶ scheduled ──领取──▶ running ──成功──▶ completed
                      ▲                 │
                      └── 重试（未达上限）┘──失败──▶ failed（达上限）
scheduled / running ──法定保留或资产已清除──▶ cancelled
```

失败重试采用有上限的指数退避；`MaxAttempts` 由配置决定。所有状态迁移在事务内完成，保证幂等键唯一约束下不会重复生成任务。

## 5. 包与模块职责

- `internal/domain`：实体、值对象、状态机、策略评估规则、领域错误。不依赖任何外部库。
- `internal/clock`：可注入时钟接口，隔离真实时间，便于测试时间相关行为。
- `internal/service`：应用用例与编排，定义仓库端口（`ports.go`），实现资产、策略、评估、清除与后台循环。
- `internal/store`：SQLite 持久化实现、数据库迁移、各实体仓库、审计仓库。
- `internal/httpapi`：HTTP 路由、中间件、响应封装与各资源处理器。
- `internal/config`：环境变量配置加载与启动时校验。
- `cmd/retentio`：可执行入口，负责装配依赖、优雅启动与关闭。

依赖方向始终指向内部稳定的领域层：`httpapi → service → domain`，`store → service(端口) → domain`。

## 6. 持久化模型与迁移策略

- 使用纯 Go 实现的 `modernc.org/sqlite`，无需 CGO 或外部数据库服务。
- 数据库文件默认位于 `./data/retentio.db`，启动时自动创建目录并执行幂等迁移。
- 迁移以“有序 SQL 步骤 + `schema_migrations` 版本表”的形式管理，可重复运行。
- 关键表：`assets`、`retention_policies`、`legal_holds`、`purge_jobs`、`audit_events`。
- 清除任务的幂等键列加唯一约束，防止并发评估产生重复任务。

## 7. API 契约

所有响应使用 JSON，成功返回 `200/201`，业务错误返回 `4xx`，内部错误返回 `5xx`。错误统一为 `{"error":{"code":"...","message":"..."}}`。

| 方法 | 路径 | 说明 |
|------|------|------|
| GET | `/healthz` | 存活探针 |
| GET | `/readyz` | 就绪探针（数据库可写） |
| POST | `/api/v1/assets` | 登记资产 |
| GET | `/api/v1/assets` | 列表资产（支持分页与分类过滤） |
| GET | `/api/v1/assets/{id}` | 获取资产 |
| POST | `/api/v1/policies` | 创建留存策略 |
| GET | `/api/v1/policies` | 列出策略 |
| GET | `/api/v1/policies/{id}` | 获取策略 |
| POST | `/api/v1/policies/{id}/disable` | 禁用策略 |
| POST | `/api/v1/legal-holds` | 创建法定保留 |
| GET | `/api/v1/legal-holds` | 列出法定保留 |
| POST | `/api/v1/legal-holds/{id}/release` | 释放法定保留 |
| POST | `/api/v1/evaluations` | 触发一次留存评估 |
| GET | `/api/v1/purge-jobs` | 列出清除任务 |
| POST | `/api/v1/purge-jobs/{id}/retry` | 手动重试失败任务 |
| GET | `/api/v1/audit` | 查询审计事件 |

## 8. 并发、幂等与校验规则

- **并发**：后台调度器与执行器使用独立 goroutine，共享数据库连接；SQLite 启用 WAL 与忙等待，保证读写安全。资产更新使用乐观版本号，冲突时返回 `conflict`。
- **幂等**：评估依据“资产 + 生效策略 + 到期日批次”生成确定性幂等键；重复评估不会产生重复任务。
- **校验**：分类必须合法、名称/所有者非空、留存时长为正、选择器非空；处理层负责请求结构校验，领域层负责业务不变量校验。
- **时间**：所有时间判断使用注入时钟，测试不依赖真实墙钟。

## 9. 测试计划与运行说明

- 领域测试：资产状态机、策略优先级与到期计算、清除任务状态迁移、分类与选择器校验。
- 服务测试：评估幂等性、法定保留阻断清除、清除重试与退避、乐观并发冲突。
- 仓库测试：迁移可重复、幂等键唯一约束、任务领取的并发安全。
- HTTP 测试：请求校验、错误映射、核心端到端链路。

运行命令：

```powershell
go test ./... -count=1
go vet ./...
go build ./...
go run ./cmd/retentio
```

## 10. 实现切片（对应标准档规模）

1. 领域层：标识、错误、分类、资产、策略、法定保留、清除任务、审计事件、策略评估规则。
2. 持久层：连接与迁移、资产/策略/法定保留/清除/审计仓库。
3. 应用层：端口、资产服务、策略服务、留存评估、清除执行、后台调度与执行循环。
4. 传输层：路由、中间件、响应封装与各资源处理器。
5. 配置与入口：环境变量配置、优雅启停的可执行入口。
