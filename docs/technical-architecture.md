# Business Token API 当前技术架构文档

> 版本：v2.1（2026-12-09：修复 P0 完整性问题；移除合同存储，改为业务系统同步订阅）
> 基线：当前工作区实现（迁移 0001–0021，`internal/` 全量代码）。
> 配套文档：数据库表设计评审见 [database-schema-review.md](database-schema-review.md)。

## 1. 结论摘要

当前系统是一个 **Go + Gin 模块化单体、API / Worker 双进程、PostgreSQL 为最终事实、Redis 承担热额度冻结与限流、React SPA 控制台** 的商业化大模型 Token 网关。

相比 v1.0（2026-12-05），当前实现已补齐：

- 专线网关核心模型：`organizations` / `org_users` / `org_access_rules`，API Key 强制组织成员关系；本系统**不存储合同**，客户余额与套餐订阅全部由业务系统经 `/internal/entitlement-events` 同步。
- 统一微单位计费内核：`quota_accounts`（最终事实）+ Redis Lua 原子冻结/释放/扣减 + `quota_frozen_records` + `billing_transactions`。
- 双轨计费：标准 Key 按 **micro-yuan（1e-6 元）** 扣同步来的现金余额；Coding Plan / Token Plan Key 按 **micro-credit** 扣订阅权益；每请求双成本落库。
- 客户订阅记录表：`org_coding_plan_subscriptions`（5 小时/周/月公平使用窗口）与 `org_token_plan_subscriptions`（自然月额度发放）分表存储，字段随业务形态不同；同类型订阅"最新同步生效"。
- 模型多渠道：`channels` + `model_channel_bindings`，OpenAI-compatible 与 Anthropic 原生协议并存，不做协议转换。
- 版本化定价：`model_price_versions`（每模型单一 active 版本）+ `ratio_versions` / `ratio_schedules`（分时段倍率）+ `mcp_tools` 按次计费。
- 财务完整性：计费事实表（usage_requests / billing_transactions / request_logs / quota_accounts / billing_orders）外键全部去除 `ON DELETE CASCADE`，账号删除不再连带销毁流水；0003 遗留账本五张表已删除，治理/对账/告警全部读 canonical 表。
- 流式可观测：首 Token 延迟、部分成功、客户端断连按实际用量结算、`billing_uncertain` 状态。
- 套餐版本化：`plans` / `plan_versions`（不可变发布版本）+ `plan_version_models` / `plan_version_seat_templates`，合同绑定套餐版本。
- 运营治理：价格/套餐版本双账号审批、对账冲正审批、高危操作审计、运营工作台 `/ops`。

已知的主要缺口见第 12 节（Kafka 发布器未实现、治理模块读取遗留表等）。

## 2. 运行形态与技术栈

| 层 | 当前实现 |
|---|---|
| 后端 | Go 1.24、Gin、`database/sql` + pgx |
| Worker | Go 独立进程，定时任务（Outbox 发布、冻结过期、周期重置、告警、对账） |
| 数据库 | PostgreSQL 16，`db/migrations` 启动时自动迁移（`cmd/api` 内嵌） |
| 热状态 | Redis 7：额度冻结账本（Lua）、多级限流、SSE 流式 lease |
| MQ | 本地部署 Kafka（ZK 模式），生产预留 `MQ_URL`；业务发布器未接入，当前为 DB Outbox 兜底链路 |
| 上游 | OpenAI-compatible Adapter + Anthropic 原生 Adapter，按渠道绑定动态构造 |
| 前端 | React 18、TypeScript、Vite、React Router、Semi Design |
| 密钥加密 | 渠道 API Key 使用 AES-256-GCM（`CHANNEL_ENCRYPTION_KEY`）加密存储 |
| 本地启动 | `make dev`：PostgreSQL + Redis + Kafka + API + Worker + Vite |
| 生产样例 | `deploy/docker-compose.production.yml`（API 3 副本、Worker 2 副本） |
| CI | GitHub Actions：`go test ./...` + 前端 vitest + 生产构建 |

## 3. 顶层架构

```text
客户应用 / 控制台用户 / 运营人员
        │
        ├── POST /v1/chat/completions   OpenAI 协议, API Key
        ├── POST /v1/messages           Anthropic 协议, API Key
        ├── GET  /v1/models             模型列表
        ├── /api/*                      客户 Session（B端 + 个人）
        ├── /api/ops/* + /admin/*       运营 Session（internal_users）
        └── /internal/health|ready|…    系统探针 / 内部接口(X-Internal-Token)
                    │
                    ▼
              Go API 单体（internal/app/api）
   gateway(relay) / identity / pricing / quota / ratelimit
   accounting / commercial / governance / observability / catalog
                    │
      ┌─────────────┼─────────────┐
      ▼             ▼             ▼
 PostgreSQL      Redis         上游模型渠道
 最终事实账本    冻结/限流/lease  OpenAI兼容 / Anthropic
      │
      ▼
 outbox_events ──► Go Worker：发布、冻结过期、周期重置、告警、对账
```

## 4. 代码结构与模块职责

```text
cmd/api             API 进程入口（bootstrap 内完成自动迁移）
cmd/worker          Worker 进程入口
cmd/migrate         独立迁移入口（up/down）
db/migrations       PostgreSQL Schema 与演示数据（0001–0021）
internal/app/api    Bootstrap、Router、HTTP Handlers（含 /ops 运营面）
internal/app/worker Worker Bootstrap 与定时 Runner
internal/gateway    网关核心：relay 流程、路由、渠道绑定、额度两阶段、Outbox、合同事件
internal/identity   用户/组织/API Key 认证、RBAC 权限、GatewayContext 装配
internal/pricing    CNY / Credits 计价公式、倍率、价格版本读取
internal/quota      配额账本模型 + Redis Lua 冻结/释放/扣减
internal/ratelimit  Redis 固定窗口多级限流（TPS/RPM/TPM/并发）
internal/accounting 财务概览（读 canonical 账本）
internal/commercial 套餐概览、充值落账、周期重置
internal/governance 运营台数据、审批、告警、对账（⚠ 部分读遗留表，见 DB 评审）
internal/modelcatalog 模型目录与渠道密钥加解密
internal/observability 系统健康报表
internal/usage      用量报表
internal/streamlease SSE 请求 lease（Redis）
internal/httpapi    RequestID / 日志中间件
internal/config     环境变量配置
internal/logging    结构化日志
internal/health     健康探针框架
web/                React 控制台 + 运营台前端
```

## 5. 网关请求链路（核心）

### 5.1 非流式 `/v1/chat/completions`

`gateway.Service.RelayChat`（`internal/gateway/relay.go`）：

1. **幂等预检**：请求头 `Idempotency-Key` 命中 `usage_requests.idempotency_key` 唯一索引时返回 409。
2. **认证**：`key_hash` 查 `api_keys`（状态/有效期/模型白名单），个人 Key 直接取用户限额；组织 Key 通过 `(user_id, org_id) → org_users` 复合外键校验成员关系，并装配组织、限额、席位与专线 CIDR；Coding/Token Plan Key 额外要求存在 active 的同步订阅记录（`SUBSCRIPTION_REQUIRED`）。
3. **模型与协议检查**：模型必须 active 且在 Key/套餐白名单内；按协议过滤 `model_channel_bindings`，无可用渠道返回 `MODEL_ROUTE_UNAVAILABLE`。
4. **定价预检**：目标模型必须存在 active 价格版本，否则 `PRICING_UNAVAILABLE`。
5. **额度装载**：按 owner（user/org/seat）+ billing unit（标准 Key → `cny`，Coding/Token Plan Key → `credit`）加载 `quota_accounts` 优先级列表，并用 `HSETNX` 将 DB 值水合到 Redis（负值修复）。
6. **预估 + 冻结**：估算 token（字符数近似）→ 计算预估成本 → `quota_frozen_records` 落库（同一事务内校验余额）→ Redis Lua 按账户顺序原子冻结 → 回写 `quota_accounts.frozen_micro_credits`（失败则回滚 Redis）。
7. **限流**：Redis 固定窗口检查 owner(org/user) TPS/RPM/TPM/并发 + seat + key 三级限额，失败释放冻结并返回 429 + 限流响应头。
8. **上游调用**：按路由决策构造 Adapter（渠道 BaseURL/解密密钥/上游模型名），携带 traceparent；响应超限读取（10MiB）保护。
9. **结算**：按实际 usage（input/output/cached/cache_write/tool tokens + MCP 次数）双轨计价；实际 > 预估时追加冻结（`ensureReservation`）；Redis Lua commit + PG 事务扣减 `quota_accounts`、写 `billing_transactions`、更新 `quota_frozen_records` 与 `usage_requests` 状态。
10. **落库 + Outbox**：`RecordUsage` 单事务写 `usage_requests` + `request_logs` + `outbox_events`（网关事件）。
11. **响应**：透传上游 JSON，附加 `X-Gateway-Request-Id` / `X-Gateway-Trace-Id` / 限流头。

失败路径：上游错误/读取失败/客户端取消 → 释放冻结与并发计数，写错误 usage 记录；结算失败 → 请求标记 `billing_uncertain`（计入不确定队列，由对账兜底）。

### 5.2 流式 SSE

- 复用 `prepare`（冻结 + 限流后）发起上游流式请求。
- 逐行转发 `data:` 事件；记录 **首 Token 延迟**（首个 `data:` 行）。
- 解析每个 chunk 中的 usage 并累加；`[DONE]` 正常收尾。
- **客户端断连**：按已收到用量立即 commit（部分成功语义），记录 `CLIENT_DISCONNECTED`。
- **上游断连**：标记 `upstream_disconnected`，按已收用量结算；无用量则释放冻结。
- 结算失败时 HTTP 仍返回 200（流已开始），请求标记 `billing_uncertain` 交由 Worker/对账处理。

### 5.3 额度两阶段（Redis + PostgreSQL）

| 操作 | Redis（Lua，原子） | PostgreSQL（最终事实） |
|---|---|---|
| Freeze | `reserveScript`：按优先级账户顺序 HINCRBY frozen | 插入 `quota_frozen_records`（Reserve 事务内校验余额）+ 逐账户 UPDATE `frozen_micro_credits` |
| Commit | `commitScript`：校验后 remaining -= actual、frozen -= estimated | 事务：扣减 `quota_accounts`、写 `billing_transactions`（幂等 `(request_id,billing_type)` + `idempotency_key` 唯一）、更新冻结记录与 usage 状态 |
| Release | `releaseScript`：frozen 回退 | 事务：回退 `frozen_micro_credits`、冻结记录置 released |
| 过期兜底 | Worker `ExpireReservations`：`FOR UPDATE SKIP LOCKED` 扫描 held 且过期 → Redis 释放 + DB 释放 | 同上 |

Redis key 形如 `credit:{owner:ID}:account:ID`，hash tag 保证同一 owner 的多账户 key 落在同一 slot（兼容 Redis Cluster）。DB 为准：装载时 `HSETNX` 水合、负值修复；漂移监控建议见 DB 评审 P1-3。

### 5.4 限流

`ratelimit.RedisGatewayLimiter`，固定窗口（分钟窗口 + 秒窗口 + TPM 计数 + 并发 INCR）：

- Owner 级：个人 = users 列；组织 = organizations 列（与套餐版本取 LEAST）。
- Seat 级：`seats` 列（组织席位）。
- Key 级：`api_keys` 列（RPM/TPM/并发）。
- TPM 用量按预估计数，响应后 `AdjustTPM` 按实际用量修正；失败/释放时回滚计数。

### 5.5 幂等语义

- 请求级：`Idempotency-Key` → `usage_requests.idempotency_key` 唯一；预检 + 唯一索引双保险。
- 结算级：`billing_transactions` 以 `(request_id, billing_type)` 与 `idempotency_key` 唯一，commit 冲突时 `ON CONFLICT DO NOTHING`。
- 事件级：`outbox_events.event_id` 唯一。

## 6. 计费引擎

### 6.1 双轨成本

每请求同时计算并落库两个成本（`usage_requests` / `billing_transactions` / `request_logs` 三表均有）：

- `cost_cny_micro`：micro-yuan，`Σ(token × 元/百万单价)` 向上取整；API 模式实际扣此账本。
- `cost_credits_micro`：micro-credit，`(input×系数 + cached×cached系数 + output×output系数 + cache_write×input系数)/10000` 向上取整；Coding/Token Plan 实际扣此账本。
- `billing_unit` 标明该请求实际扣费的账本（`cny` / `credit`）。

MCP 工具：CNY 按 `mcp_tools.price_cny_micro_per_call × 次数`；Credits 按 `output_credit_coeff_micro × 次数`。

### 6.2 账本优先级

`quota_accounts` 按 `priority` 升序消费，`allocate` 按账户可用量顺序拆分冻结与扣减：

```text
席位 5 小时(10) → 席位周(20) → 席位月(30) → 组织周期包(40) → 加油包(45) → 余额(50)
```

溢出策略：`reject` / `downgrade` / `organizational_pool` / `booster`（CHECK 约束）。

### 6.3 价格与倍率版本

- `model_price_versions`：每模型同时只有一个 `active`（部分唯一索引），`version_no` 单调，双账号审批（`created_by` / `approved_by`），字段含 CNY 四项单价 + 三项 credit 系数。
- `ratio_versions`：场景倍率版本（scope: global/model/plan/seat/org），`reason`/`remark` 审计。
- `ratio_schedules` + `holiday_calendars` + `holiday_dates`：按星期/时段/节假日把请求时间解析为 scene，再匹配倍率。
- 每请求落库 `price_version` / `ratio_version` 与 JSONB 快照，支持审计与重放。

## 7. 商业套餐与订阅（业务系统同步制）

本系统**不存储客户合同**。客户余额与套餐订阅由业务系统经 `POST /internal/entitlement-events` 同步（loopback 或 `X-Internal-Token`），事件幂等（`event_id` 唯一）：

| 事件 | 行为 |
|---|---|
| `balance_issue` | upsert 组织/用户 CNY 余额账户（`quota_accounts`，unit=cny） |
| `package_issue` / `package_reset` | upsert 周期包/加油包额度（credit 账本，priority 40/45） |
| `coding_plan_subscribe` | 记录 Coding Plan 订阅（tier、席位数、5h/周/月窗口额度快照）；旧的 active 记录自动过期，最新同步生效 |
| `token_plan_subscribe` | 记录 Token Plan 订阅（tier、席位数、自然月发放额度、period_key） |
| `subscription_expire` | 按类型/外部订阅号将订阅置为 expired |
| `seat_issue` | 创建/更新席位，并按套餐版本席位模板开窗（5h/周/月，priority 10/20/30） |
| `entitlement_expire` | 按 `source_id` 过期额度账户 |
| `status_change` | 更新组织状态（可携带订阅状态） |

订阅记录表（数据结构随业务形态分离）：

- `org_coding_plan_subscriptions`：`tier`、`seat_count`、`five_hour/weekly/monthly_credits_micro`、`external_id`（业务系统订阅号，`(org_id, external_id)` 唯一）；每组织每类型仅一条 active（部分唯一索引）。
- `org_token_plan_subscriptions`：`tier`、`seat_count`、`monthly_credits_micro`、`period_key`（发放周期）。

`plans` 仍是产品目录（`billing_mode ∈ api/coding_plan/token_plan/…`），`plan_versions` 为不可变销售版本（权益/限流/席位模板）；订阅通过 `plan_id` / `plan_version_id` 关联版本，运行时限额与套餐模型白名单由订阅解析。

API Key 归属：永远属于 `users`；`key_type ∈ standard | coding_plan | token_plan` 决定扣费账本；Plan Key 强制归属组织（数据库 CHECK），标准 Key 扣 CNY 余额。

## 8. Worker（`internal/app/worker`）

| 任务 | 周期 | 说明 |
|---|---|---|
| 周期权益重置 | `WORKER_INTERVAL`（默认 5s） | `commercial.ResetPeriods` 生成新周期 `quota_accounts` |
| Outbox 发布 | 同上 | 扫 `outbox_events` pending → 标记 published（**未接 Kafka 发布器**，见 12 节） |
| 冻结过期 | 同上 | `ExpireReservations` 释放超时冻结（Redis + DB） |
| 告警评估 | 同上 | `governance.EvaluateAlerts`（读取遗留 usage_events，见 DB 评审） |
| 对账 | `RECONCILE_INTERVAL`（默认 1h） | `CreateReconciliationRun` 生成差异记录（当前对账源为遗留表，见 DB 评审 P0-2） |

## 9. API 面

| 分组 | 路由 | 认证 |
|---|---|---|
| 网关 | `POST /v1/chat/completions`（非流式/SSE）、`POST /v1/messages`（Anthropic）、`GET /v1/models` | API Key |
| 客户控制台 | `/api/auth/login|logout|session`、组织列表、request-logs、usage/report、finance/overview、billing/overview、system/health|stream-metrics、finance-center（含 CSV）、alerts、settings、members、api-keys CRUD/rotate/status、operation-audits（含 CSV）、模型目录 | Session + RBAC（`usage:read` 等） |
| 运营台 | `/api/ops/*` 与 `/admin/*`（同 handler 双挂载）：客户管理、模型/价格审批、套餐版本、审计、财务对账 | internal_users Session + RBAC |
| 内部 | `/internal/health|ready`、`/internal/entitlement-events`、`/internal/usage/reports`、`/internal/reconciliation/*` | loopback 或 `X-Internal-Token` |

统一网关错误码（JSON `error.code`）：`KEY_INVALID` / `KEY_EXPIRED` / `ORG_MEMBERSHIP_INVALID` / `MODEL_NOT_ALLOWED` / `PROTOCOL_NOT_SUPPORTED` / `MODEL_ROUTE_UNAVAILABLE` / `PRICING_UNAVAILABLE` / `CREDITS_INSUFFICIENT` / `RATE_LIMIT` / `IDEMPOTENCY_KEY_REUSED` / `UPSTREAM_ERROR` / `BILLING_ERROR` 等。

## 10. 数据与存储总览

- 迁移策略：`cmd/api` 启动即执行 `db.Migrate`（schema_migrations 记账，支持 down）；0022–0024 为当前商业模型基线。
- 核心事实表：`quota_accounts`（最终额度事实）、`quota_frozen_records`、`billing_transactions`、`usage_requests`。
- 事件表：`outbox_events`（网关事件）、`contract_sync_events`、`request_state_events`。
- 展示/报表：`request_logs`（与 usage_requests 双写，见 DB 评审）、`reconciliation_runs/differences/approvals`。
- 全表清单与逐表评审见 [database-schema-review.md](database-schema-review.md)。

## 11. 安全、可观测性与部署

- **认证**：外部用户与内部运营账号分表分 Session（`users`+`sessions`、`internal_users`+`internal_sessions`），Session 仅存 token hash；密码 bcrypt。
- **RBAC**：`identity/rbac.go` 权限点（usage/finance/billing/apikey/audit/settings/member/alert/operations 等），handler 级 `requirePermission`。
- **审批流**：价格/套餐版本需不同账号审批；对账冲正先审批后执行；高危操作写 `operation_audits`。
- **密钥**：渠道 API Key AES-256-GCM 加密存储，日志仅 last4；生产强制显式 `CHANNEL_ENCRYPTION_KEY`。
- **可观测**：`/internal/health`（PG/Redis/Kafka TCP 探针 + 进程信息 + 配置指纹）、request/trace id 中间件、流式指标（active/peak/total）、`request_logs` 报表。
- **部署**：compose 生产样例（API 3 / Worker 2 副本）；Worker 多副本安全依赖 `SKIP LOCKED` 与幂等唯一键。

## 12. 当前差距与风险

（v2.1 已修复：财务表级联删除风险、治理读遗留死表、活跃合同唯一性——合同概念已移除，详见 DB 评审。）

1. **Kafka 发布器未实现**：Worker 直接把 `outbox_events` 标记为 published，未真正投递 MQ；下游事件消费不可用。当前依赖 DB Outbox/WAL 兜底与 `/internal` 拉取接口。
2. **Redis/PG 双写顺序**：Freeze 先 Redis 后 DB，进程在两步间崩溃时存在漂移窗口；现有兜底为过期释放 + HSETNX 水合，建议增加对账校准任务。
3. **多管理员的组织受限**：`org_users` 部分唯一索引限制每组织仅 1 个 admin（业务上需确认是否为最终决策）。
4. **历史数据增长无分区/归档策略**：usage_requests / request_logs / billing_transactions / outbox_events 按时间无限增长。
5. 旧内部 relay（`internal/relay`）已被 gateway Adapter 体系取代，建议后续删除避免混淆。

## 13. 测试与 CI

- 后端：`go test ./...`（gateway relay/store、identity、pricing、config、httpapi、commercial 等均有单测）。
- 前端：`cd web && npm test -- --run`（vitest + Testing Library）。
- CI：GitHub Actions 双 job（Go / Node 20），PR 与 push 触发。
- 压测：`scripts/load-test.mjs`。
