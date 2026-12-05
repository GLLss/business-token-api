# Business Token API 当前技术架构文档

> 版本：v1.0  
> 整理时间：2026-12-05  
> 基线：当前工作区实现与 `design/系统架构设计.md` 的对照  
> 测试证据：`go test ./...` 通过；`cd web && npm test -- --run` 通过；`go build ./...` 与前端生产构建通过。

## 1. 结论摘要

当前系统是一个 **Go + Gin 模块化单体、API/Worker 双进程、PostgreSQL 为最终事实、Redis 承担限流与流式 lease、前端 React SPA** 的商业化 Token 网关。

整体业务骨架已经覆盖：

- OpenAI-compatible `/v1/chat/completions` 非流式与 SSE 流式代理。
- API Key 认证、模型权限、用户级限流、额度预检查与冻结。
- 周期权益、加油包、席位额度、余额的优先级扣减。
- usage 事件 + Outbox + Worker 异步结算。
- 客户控制台、内部运营工作台、价格/配置审批发布、对账与审计。
- 请求 ID / W3C traceparent、健康检查、观测报表、压测脚本和生产部署样例。

但当前实现 **不是设计文档的完整等价实现**。主要偏差集中在：

1. Redis 未承担热额度预扣；额度冻结仍直接在 PostgreSQL 事务中完成。
2. Kafka 只有配置和 TCP 健康探测，实际没有 MQ 生产/消费；Worker 直接扫描数据库 Outbox。
3. 实际扣费 credits 使用 `total_tokens`，没有按模型价格、输入/输出单价和倍率换算。
4. 渠道与路由规则只有数据展示层，没有接入请求运行时。
5. 配置/价格版本有审批和状态流转，但配置快照不会热更新 API 内存，也没有灰度发布。
6. 运营后台后端挂在 `/api/ops/*`，前端挂在 `/ops/*`，不是设计中的独立 `/admin/*` 后端边界。
7. 多租户组织、席位绑定管理、OIDC/SAML、MFA 强制、CSRF Cookie、IP 白名单等设计能力尚未完整落地。

## 2. 运行形态与技术栈

| 层 | 当前实现 |
|---|---|
| 后端 | Go 1.24、Gin、database/sql + pgx |
| Worker | Go 独立进程，定时扫描 Outbox、过期冻结、周期权益、告警与对账 |
| 数据库 | PostgreSQL 16，Schema 由 `db/migrations` 自动迁移 |
| 缓存/热状态 | Redis 7：固定窗口限流、SSE request lease |
| MQ | 本地部署 Kafka，生产环境预留 `MQ_URL`；业务代码当前未接入 Kafka |
| 上游 | 单一 OpenAI-compatible 上游 Adapter |
| 前端 | React 18、TypeScript、Vite、React Router、Semi Design、自定义 fetch client |
| 本地启动 | `make dev` 启动 PostgreSQL、Redis、Kafka、API、Worker、Vite |
| 生产样例 | `deploy/docker-compose.production.yml` 预留 API 3 副本、Worker 2 副本 |
| CI | `.github/workflows/ci.yml` |

### 2.1 顶层架构

```text
客户应用 / 控制台用户 / 运营人员
        │
        ├── POST /v1/chat/completions          API Key
        ├── /api/*                             客户 Session
        ├── /api/ops/* + /ops/* 页面           运营 Session
        └── /internal/health|ready             系统探针
                    │
                    ▼
              Go API 单体
   relay / identity / commercial / accounting
   governance / observability / usage
                    │
      ┌─────────────┼─────────────┐
      ▼             ▼             ▼
 PostgreSQL      Redis         上游模型
 最终事实       限流/lease    OpenAI-compatible
      │
      ▼
 usage_outbox
      │
      ▼
 Go Worker：结算、释放、重置、告警、对账
```

## 3. 代码结构

```text
cmd/api            API 进程入口
cmd/worker         Worker 进程入口
cmd/migrate        迁移入口
db/migrations      PostgreSQL Schema 与演示数据
internal/app/api   API Bootstrap、Router、HTTP Handlers
internal/app/worker Worker Bootstrap、Runner
internal/identity  用户、Session、RBAC、API Key、请求日志读取
internal/relay     /v1 代理、SSE、上游 Adapter
internal/ratelimit Redis 固定窗口限流
internal/streamlease Redis SSE lease
internal/accounting 冻结、请求/usage 落库、Outbox 结算
internal/commercial 套餐、权益、加油包、席位、扣减
internal/governance 客户/价格/路由/配置/对账/风控/运营
internal/observability 系统健康报表
internal/httpapi/middleware Request ID、Trace、访问日志
web/src            客户控制台与运营工作台
docs               运行手册、生产准入、容量模板
scripts/load-test.mjs 压测脚本
```

实现没有完全采用设计文档中的 `domain/service/repository/infrastructure` 分层，而是以业务包 + Store + HTTP Handler 的方式组织。模块边界可用，但 Store 直接持有 SQL，领域层与持久层耦合较紧。

## 4. API 面

### 4.1 系统探针

- `GET /internal/health`
- `GET /internal/ready`

健康检查当前探测 PostgreSQL、Redis、Kafka 的 TCP 连通性，返回进程、环境、版本、配置指纹和依赖状态。

### 4.2 模型调用

当前仅实现：

- `POST /v1/chat/completions`
  - 非流式：同步代理并解析 `usage`。
  - 流式：SSE 代理，记录首 Token 延迟和断连状态。

未实现设计中的：

- `POST /v1/completions`
- `POST /v1/embeddings`
- `GET /v1/models`

### 4.3 客户控制台 `/api`

主要接口包括：

| 模块 | 当前接口 |
|---|---|
| 认证 | `POST /api/auth/login`、`POST /api/auth/logout`、`GET /api/auth/session` |
| 请求 | `GET /api/request-logs`、`GET /api/request-logs/:id` |
| 用量 | `GET /api/usage/report` |
| 财务 | `GET /api/finance/overview`、`GET /api/finance-center`、CSV 导出 |
| 额度 | `GET /api/billing/overview` |
| API Key | `GET/POST /api/api-keys`、rotate/status/delete |
| 分析 | `GET /api/governance/analysis` |
| 模型价格 | `GET /api/governance/model-prices` |
| 告警 | `GET/POST/PATCH /api/governance/alerts` |
| 审计 | `GET /api/operation-audits`、CSV 导出 |
| 设置 | `GET/PUT /api/governance/settings`、`GET /api/governance/members` |
| 系统 | `GET /api/system/health`、`GET /api/system/stream-metrics` |

当前权限以 `internal/identity/rbac.go` 中的 `admin/user` 角色和权限字符串控制。

### 4.4 内部运营

后端实际注册在：

- `GET /api/ops/dashboard`
- `GET /api/ops/recent-requests`
- `GET /api/ops/models`、`PATCH /api/ops/models/:name/status`
- `GET /api/ops/organizations`、`GET /api/ops/organizations/:id/members`、`PATCH /api/ops/organizations/:id/members/:user_id/role`
- `GET /api/ops/users`、角色/状态变更
- `GET /api/ops/audits`
- 客户、套餐、价格版本、渠道、路由、配置版本
- 对账 Run / Difference / approve / resolve / reverse
- 风控 apply/remove
- `GET /api/ops/metrics`

前端路由为 `/ops/*`，登录入口为 `/admin/login`，但后端没有 `/admin/*` API 前缀。

## 5. 核心链路

### 5.1 非流式调用

```text
RequestID / Trace 中间件
→ Bearer API Key SHA-256 查库认证
→ 用户/Key 状态和有效期检查
→ models 表检查模型 active
→ API Key allowed_models 检查
→ Redis 用户固定窗口限流
→ PostgreSQL 额度可用量检查 + frozen_reservations 冻结
→ OpenAI-compatible Adapter 调上游
→ 读取响应，限制 10MB
→ 解析 usage
→ 异步队列写 request_logs
→ 成功/partial_success 生成 usage_events + usage_outbox
→ Worker 幂等结算并释放冻结
```

失败、取消、上游错误会写请求日志并释放冻结。异步日志队列容量 256，队列满时当前实现会丢弃该条日志。

### 5.2 流式调用

在认证、模型权限、限流、冻结之后，流式请求额外通过 Redis `SETNX` 获取 request lease：

- lease key：`stream:lease:<request_id>`
- TTL：5 分钟
- 正常结束时主动释放
- 连接中断时 defer 释放，TTL 兜底

SSE 处理会统计：

- 首 Token 延迟
- 收到的 usage chunk
- `[DONE]` 是否出现
- 客户端断开
- 上游异常断开
- `partial_success`
- `billing_uncertain`

但当前没有独立的 Worker 兜终态扫描，将所有 `billing_uncertain` 请求补偿成明确账务。

### 5.3 额度与结算

可用额度计算来源：

1. `balances.cash_credits + grant_credits - frozen_credits`
2. `entitlement_balances.remaining_credits`
3. `booster_packs.remaining_credits`
4. `seat_quotas.remaining_credits`

Worker 结算时的扣减顺序为：

```text
五小时权益 → 周权益 → 月权益 → 加油包 → 席位额度 → 现金/赠金余额
```

实际落账：

- `ledger_entries.credits = total_tokens`
- `ledger_entries.event_id` 唯一，保证重复结算只扣一次。
- `usage_events.event_id`、`usage_outbox.event_id` 也具备幂等约束。
- `frozen_reservations.request_id` 唯一。

冻结超时由 Worker 释放并写 `compensation_tasks`。注意：冻结可用量是全源汇总，但冻结数值只体现在 `balances.frozen_credits`，不是按权益来源精确冻结。

### 5.4 周期权益重置

Worker 按 UTC 计算：

- `five_hour`
- `weekly`
- `monthly`

并幂等写入：

- `entitlement_balances`
- `seat_quotas`

同时将过期加油包置为 `expired`。

席位配额当前硬编码：

- 五小时：10,000 credits
- 周：50,000 credits
- 月：200,000 credits

套餐定义中的席位规则未完全配置化。

## 6. 数据模型

当前核心表：

| 分类 | 表 |
|---|---|
| 身份会话 | `users`（外部用户）、`internal_users`（内部运营人员）、`sessions`、`internal_sessions` |
| API 凭证 | `api_keys` |
| 模型与请求 | `models`、`request_logs`、`request_state_events` |
| 余额账务 | `balances`、`usage_events`、`usage_outbox`、`ledger_entries`、`frozen_reservations`、`compensation_tasks` |
| 商业权益 | `plans`、`plan_entitlements`、`user_subscriptions`、`entitlement_balances`、`booster_packs`、`seats`、`seat_quotas` |
| 财务中心 | `model_prices`、`billing_orders`、`recharges` |
| 告警设置 | `alert_rules`、`alert_events`、`notifications`、`org_settings` |
| 运营治理 | `organizations`、`contracts`、`org_users`、`org_access_rules`、`price_versions`、`model_channels`、`routing_rules`、`config_versions` |
| 对账风控 | `reconciliation_runs`、`reconciliation_differences`、`reconciliation_approvals`、`risk_controls` |
| 审计 | `operation_audits` |

与设计相比，当前模型是“以用户为中心”的简化版，缺少独立的 `organizations`、组织成员关系、合同、席位绑定、项目、比例规则、灰度规则等模型。同时迁移中包含大量演示账号、演示客户和演示请求日志，不适合直接作为生产 Schema 演进基线。

## 7. 商业与治理能力

### 7.1 套餐与额度

已实现：

- 套餐、套餐周期权益
- 五小时/周/月权益余额
- 加油包
- 席位与席位额度
- 套餐总览
- 周期重置
- 扣减优先级

未完全实现：

- 组织级套餐和合同管理
- 客户可自助管理席位绑定
- 可配置席位额度
- 溢出策略的完整运行时语义
- 精确到权益来源的冻结

### 7.2 API Key

已实现：

- SHA-256 存储、前缀展示
- 创建时一次性返回明文
- 标准/Coding Plan 类型字段
- 模型白名单
- 按 Key 配置 RPM
- 有效期
- 轮换、禁用、删除
- 操作审计

差异：

- Key 属于用户而不是组织。
- 轮换会立即替换 Key，没有新旧 Key 并行期。
- Key 级 IP 白名单未实现。
- `last_used_at` 每次认证都会写库，存在热路径额外写放大。

### 7.3 价格版本

已实现：

- 草稿 → 审批 → 发布
- 审批人与创建人不能相同
- 发布后更新 `model_prices`
- 操作审计

差异：

- Relay 结算未读取模型价格。
- 无倍率规则、缓存 Token、工具 Token、上下文分段计价。
- 实际扣费仍为 Token 数量。

### 7.4 渠道与路由

已实现：

- `model_channels`、`routing_rules` 的列表查询
- 运营页面展示
- 模型状态上下线

未实现：

- 权重选择
- 多渠道 Failover
- 熔断
- 区域/组织/Key 路由匹配
- 运行时动态渠道路由
- 当前所有请求仍走全局 `UPSTREAM_BASE_URL`

### 7.5 配置发布

已实现：

- 配置 payload + snapshot JSONB
- 草稿、审批、发布、回滚状态
- 审批人与创建人不能相同
- 操作审计

未实现：

- API 内存配置快照加载
- 版本校验和原子热替换
- 灰度规则
- 发布事件广播
- 发布后自动生效于热路径

### 7.6 对账与风控

Worker 每小时创建一次近一小时对账 Run，识别：

- 成功请求缺 usage：`missing_usage`
- settled usage 缺账务：`missing_billing`
- 超时仍 held 的冻结：`frozen_leak`

支持：

- 差异审批
- `auto_fixed` / `manual_confirmed` 人工确认
- 先审批后冲正
- 风控记录创建/移除
- 高危操作审计

差异：

- 冲正目前主要写 `compensation_tasks` 和差异状态，不会自动修正用户余额或权益。
- 未覆盖上游账单、Redis/PG 热视图、billing 与 entitlement 流水等完整设计维度。
- 风控记录未接入 `/v1` 请求拦截。

## 8. 前端架构

### 8.1 技术栈

- React 18
- TypeScript
- Vite
- React Router 6
- Semi Design
- Vitest + Testing Library

### 8.2 客户控制台

路由在 `web/src/App.tsx`：

- `/login`
- `/console/overview`
- `/console/api-keys`
- `/console/request-logs`
- `/console/trace/:traceId`
- `/console/finance`
- `/console/system-health`
- `/console/plans`
- `/console/finance-center`
- `/console/analysis`
- `/console/model-prices`
- `/console/alerts`
- `/console/audit-logs`
- `/console/settings`

### 8.3 运营工作台

运营角色登录后进入 `/ops/*`：

- `/ops/overview`
- `/ops/models`
- `/ops/organizations`
- `/ops/finance`
- `/ops/users`
- `/ops/audit`

### 8.4 状态与 API Client

- `AuthContext` 管理登录态。
- Token 保存在 `localStorage`，请求时通过 `Authorization: Bearer` 携带。
- `web/src/lib/api.ts` 是简单 fetch 封装。
- 未使用设计中的 OpenAPI 生成 client 和 TanStack Query。
- 前端菜单来自后端 RBAC，但页面级 403 仍依赖后端权限校验兜底。

## 9. 可观测性

已实现：

- Request ID 和 Trace ID 中间件。
- 解析 W3C `traceparent` 中的 trace id。
- 上游请求携带 `X-Trace-ID`。
- 结构化 JSON stdout 日志。
- `/internal/health` 依赖健康状态。
- 请求日志包含状态、延迟、Token、流式、首 Token 延迟、上游断连。
- 观测报表统计成功率、P95、流式、断连、计费不确定等。
- 运营指标统计 QPS、成功率、P95、首 Token P95、限流命中、待结算和未发布 Outbox。
- 压测脚本支持并发、持续时间和流式开关。

差异：

- 未接入 OpenTelemetry SDK 和后端 tracing 系统。
- 未暴露 Prometheus metrics。
- `mq_lag` 实际是未消费 Outbox 数量，不是 Kafka consumer lag。
- Worker、Kafka、Redis 故障的完整告警链路依赖外部平台，代码内仅提供基础数据。

## 10. 安全模型

当前已具备：

- 用户密码 bcrypt。
- Session 明文不落库，保存 SHA-256 hash。
- API Key 保存 hash，创建时一次性返回。
- 后端 RBAC 中间件。
- 高危运营操作写 `operation_audits`。
- 前端区分客户登录与运营登录入口。

当前未达到设计要求：

- Session Token 保存在浏览器 `localStorage`，不是设计中的 SameSite Cookie + CSRF。
- `/admin/login` 只是前端运营入口，后端仍复用 `/api/auth/login`。
- 没有 SSO、OIDC、SAML。
- 没有强制 MFA；`org_settings.mfa_required` 仅存储和展示。
- IP 白名单字段存在，但未在认证和 `/v1` 热路径执行。
- 无组织级数据隔离，因为核心身份模型仍以 `user_id` 为主。
- 权限矩阵硬编码在 Go 代码中，不是设计建议的权限配置表。
- `/internal` 的网络隔离、mTLS、签名依赖部署层，代码未实现认证。

## 11. 部署与运维

本地：

- `docker-compose.yml` 启动 PostgreSQL、Redis、Zookeeper、Kafka。
- `make dev` 同时启动 API、Worker 和前端。

生产样例：

- API 3 副本、Worker 2 副本。
- 依赖通过环境变量注入 PostgreSQL、Redis、Kafka、上游。
- 健康检查仍是容器内置命令，未直接调用 `/internal/health`。
- 生产 PostgreSQL/Redis/Kafka HA、PITR、多可用区、网关/WAF/内网隔离未包含在仓库内。

运维文档已覆盖：

- 发布顺序：迁移 → Worker → API 灰度 → 前端。
- 回滚策略。
- PostgreSQL、Redis、Kafka、上游故障处理。
- 备份 RPO/RTO 目标。

## 12. 与原架构设计的对照结论

| 设计项 | 实现状态 | 说明 |
|---|---|---|
| 模块化单体 | 大体符合 | Go 单仓库、业务包边界清楚，但未采用设计中的 domain/service/repository 分层 |
| API + Worker 双进程 | 符合 | API 处理热路径，Worker 处理结算、过期、重置、告警、对账 |
| PostgreSQL 最终事实 | 符合 | 请求、usage、Outbox、账务、权益、治理、审计均落 PostgreSQL |
| Redis 预扣 | 明显偏差 | Redis 仅限流和 SSE lease；额度冻结直接在 PostgreSQL 完成 |
| MQ 事件驱动 | 明显偏差 | Kafka 未接入；Worker 直接扫数据库 Outbox |
| Outbox 幂等结算 | 基本符合 | `usage_events`、`usage_outbox`、`ledger_entries` 有幂等键 |
| 模型定价 | 明显偏差 | 价格表和版本已建，但实际扣 credits 为 `total_tokens` |
| 流式代理 | 部分符合 | SSE、lease、首 Token、断连、部分成功已实现；状态机和兜终态不完整 |
| 商业权益 | 大体符合 | 周期权益、加油包、席位、余额和扣减顺序已实现，但组织化/配置化不足 |
| 渠道路由 | 未接入运行时 | 仅数据表和页面展示 |
| 配置发布 | 部分符合 | 审批/发布/回滚状态完整，但无热更新和灰度 |
| 对账 | 部分符合 | 已识别关键差异并支持审批，但冲正不修正账务，维度有限 |
| 客户控制台 | 大体符合 | 核心页面和 API 可用，路径与设计有差异 |
| 运营后台 | 部分符合 | 功能可运营，但 `/admin` 边界、独立认证和部分 CRUD 不完整 |
| 权限安全 | 部分符合 | 有 RBAC、hash、审计；缺组织隔离、MFA、CSRF、IP 白名单 |
| 可观测性 | 部分符合 | 有 request/trace、报表、压测；无 OTel/Prometheus |
| 生产部署 | 部分符合 | 有样例和运行手册；云 HA、WAF、正式压测未验收 |

## 13. 技术债与优先改进建议

1. **计费正确性优先**：将模型价格和价格版本接入 Worker 结算，补齐输入/输出 Token、倍率、整数 credits 计算和账务快照。
2. **统一热额度层**：要么按设计把预扣迁到 Redis 并定义 PG 重建/对账机制，要么修订设计为“PG 冻结 + Redis 限流/lease”，避免架构文档失真。
3. **补齐 MQ 语义**：接入 Kafka producer/consumer，或把当前实现明确定义为 DB Outbox Polling Publisher，修正 `mq_lag` 指标。
4. **渠道路由生效**：让 Adapter 根据 routing rules 选择渠道，补权重、健康度、失败转移和熔断。
5. **配置快照热更新**：发布后生成可加载快照，API 定期拉取并原子替换，支持回滚和灰度。
6. **运营边界重构**：将运营 API 收敛到 `/admin/*`，后端独立权限校验，前端 `/ops` 仅作为展示路由。
7. **组织与席位模型补齐**：引入 organization、organization_user、seat binding，替换当前以单一用户为主的数据范围。
8. **安全加固**：改用 HttpOnly SameSite Cookie + CSRF，或明确 Bearer/localStorage 风险；强制运营 MFA；实现 Key/IP 白名单。
9. **生产化迁移拆分**：将 demo fixtures 从核心迁移拆到独立 seed 命令，避免生产库携带演示数据。
10. **一致性验收自动化**：覆盖重复事件、Worker kill、队列满、上游断开、冻结过期、对账冲正等故障路径。

## 附录：2026-12-05 整改实施状态

本轮已把 `/v1` 热路径切换到专线网关核心实现，并新增 `0012_dedicated_gateway_core` 迁移：

- 新增B端客户组织、合同、组织成员、专线准入、席位绑定和组织级限额。
- API Key 以 `user_id` 为强制属主；`org_id` 可为空。空值表示个人 Key，非空值通过 `(user_id, org_id)` 外键限制为该用户所属客户组织内的 Key。
- 个人 Key 使用 `owner_type='user'` 的额度与用户级限流；组织 Key 使用 `owner_type='org'`/`seat` 的额度、组织限流、合同与专线白名单。
- 新增 `quota_accounts`、`quota_frozen_records`、`usage_requests`、`billing_transactions`、`outbox_events`、`ratio_versions`、`runtime_config_snapshots`。
- Redis 热账本按用户/组织/席位所有者 hash tag 使用 Lua 原子冻结；PostgreSQL 同步维护冻结状态，仍是最终事实。
- 计费改为 `micro_credit`，按输入/输出/缓存/工具 Token 与模型价格、倍率版本计算，请求保留价格与路由快照。
- `/v1` 返回网关请求/Trace 与限流响应头，支持 `GET /v1/models` 和 `Idempotency-Key`。
- Worker 现在处理遗留 Outbox、发布网关 canonical Outbox、释放过期冻结、重置周期、告警和对账。
- 运营接口新增 `/admin/*` 别名；内部合同事件、用量报表和对账接口已挂到 `/internal/*`。
- 本地迁移 `0012` 已完成 down/up 验证；Go/前端测试与构建通过。

尚未在本轮完全落地的部分：真实 Kafka 客户端与 `acks=all` 生产投递（当前 canonical Outbox 为可替换的 DB 派发边界）、OpenTelemetry/Prometheus exporter、控制面长驻热加载守护、多区域接入、多供应商故障演练和正式容量压测。
