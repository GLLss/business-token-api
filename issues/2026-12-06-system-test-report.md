# 系统测试报告与 Issue 清单（2026-12-06）

- 仓库：`/Users/edy/workspace/QuantumNous/business-token-api`
- 分支 / 提交：`codex/internal-ops-platform` / `177aec1`
- 结论：**不允许进入发布/验收**。单元测试和基础控制台链路可跑通，但网关计费主链路、用量审计、合同额度同步、价格审批发布均存在阻断性缺陷。

## 1. 测试环境

| 项目 | 值 |
|---|---|
| API 测试实例 | `http://127.0.0.1:18080`，独立于已运行的 `8080` 实例 |
| 依赖 | Docker 中的 PostgreSQL 16、Redis 7、Kafka/Zookeeper |
| 模拟上游 | 本地 Python HTTP/SSE 服务，监听 `127.0.0.1:18081` |
| 测试数据 | 使用 seed 账号 `Demo123!`；测试后已恢复渠道 URL、模型协议、价格版本等临时修改，并清理 `codex-*` API Key、渠道、事件和临时价格版本 |
| 说明 | 为绕过 P0-01 后验证下游链路，曾临时给 `model_price_versions` 加 `updated_at` 列，并把测试渠道 base URL 改为本地 mock；测试后已恢复 |

## 2. 测试用例矩阵与执行结果

| ID | 场景 | 预期 | 实际结果 | 结论 |
|---|---|---|---|---|
| TC-001 | `make test`、`make build` | Go/Web 测试与构建通过 | Go 全部通过；Vitest 2/2 通过；构建通过 | PASS |
| TC-002 | `/internal/health`、`/internal/ready` | PostgreSQL/Redis/Kafka 可达，健康检查返回 200 | 200，三个依赖 pass；但 readiness 是静态 pass，health 只做 TCP 探测 | PASS，附设计问题 |
| TC-003 | 外部/内部登录、错误密码、surface 隔离、logout 后 token 失效 | 正确区分身份，logout 后 401 | 基本符合；ops 账号必须 `surface=ops` | PASS |
| TC-004 | RBAC：无 token、无效 token、finance 访问用户管理、ops 访问用户管理、内部账号访问客户 API Key | 401/403/200 符合矩阵 | API 层符合 | PASS |
| TC-005 | API Key 创建、组织成员校验、rotation、禁用/启用、删除、跨用户访问 | 有效 key 可用，旧 key 失效，跨用户 404 | 核心生命周期符合；允许未知名模型、审计接口控制台会 403 | PARTIAL FAIL |
| TC-006 | `/v1/models`、模型权限、无效请求 | 只返回可用模型，未授权返回 403，无效返回 400 | 认证/权限正确；但可用模型没有校验路由/价格，实际调用阻断 | FAIL |
| TC-007 | OpenAI 兼容非流式与 SSE 流式 | 返回上游内容，计费成功，usage/audit 完整 | 临时绕过价格后，上游内容可达；但 usage INSERT 崩、billing commit 失败、个人 key panic | FAIL |
| TC-008 | Anthropic 原生 `/v1/messages` | seed 模型可走 Anthropic channel | seed `claude-3-5-sonnet.protocols` 只有 OpenAI，直接返回 `PROTOCOL_NOT_SUPPORTED`；流式异常分支还会 panic | FAIL |
| TC-009 | 冻结、扣减、释放、过期释放 | 不超扣、失败释放、成功扣减 | 个人 key panic；组织 key 成功上游后 commit 失败，frozen 持续累计直到过期 | FAIL |
| TC-010 | `Idempotency-Key` 重复请求 | 第二次返回冲突或幂等结果 | usage 未落库，重复 key 继续新建请求和冻结 | FAIL |
| TC-011 | 网关限流 | 超限返回 429、稳定错误码、限流响应头 | 429 可触发；错误码是 `RATE_LIMIT` 而非文档的 `rate_limit_exceeded`，无 `Retry-After`/限流 headers | PARTIAL FAIL |
| TC-012 | `/internal/contract-events` balance/package | 新增组织余额/包，重复事件幂等 | `balance_issue` 直接 422：ON CONFLICT 无匹配唯一约束 | FAIL |
| TC-013 | `/internal/contract-events` status_change/usage_report/坏请求 | 合法处理，非法 422 | status/report 可处理；坏请求 400；错误响应暴露原始 SQL 错误 | PARTIAL FAIL |
| TC-014 | Worker Outbox、过期冻结、周期重置、对账 | 可靠发布/释放/重置 | Outbox pending 可被标记 published；但没有 Kafka 发布动作，等于本地直接确认 | PARTIAL FAIL |
| TC-015 | 价格版本创建、他人审批、发布、老价格退役 | 双人审批后才生效，同一 active 版本唯一 | 老 ops 接口发布 500；新 catalog 接口创建人可未经审批直接发布 | FAIL |
| TC-016 | 用量报告、请求日志、明细权限 | 只能看到本人/被授权团队数据 | 明细跨用户 404；报告按本人隔离；但 `team` 语义未在 request logs 实现 | PASS（安全），附功能缺陷 |
| TC-017 | 渠道密钥创建/加密存储 | 明文不落库，只返回 last4 | API key AES-GCM 加密存储，列表只返回 last4 | PASS |
| TC-018 | 控制台静态入口、前端认证存储 | 页面可访问，登录态安全 | Vite 页面 200；token 返回 JSON 并存 localStorage | PASS，附安全设计问题 |
| TC-019 | 正式容量压测 | 按目标执行 P95/泄漏验证 | 未执行：网关主链路已被 P0 阻断 | BLOCKED |

## 3. Issue 清单

优先级定义：P0=主流程阻断/资金或审计错误；P1=核心功能、安全或治理承诺失效；P2=可靠性、一致性、可维护性问题。

### P0

#### P0-01：活跃价格查询引用不存在的列，网关所有可路由请求被阻断
- 状态：Fixed（2026-12-06）
- 优先级：P0
- 位置：`internal/pricing/store.go`，`Price()` 查询 `model_price_versions.updated_at`
- 复现：使用任意有效 API Key 调用 `/v1/chat/completions`
- 实际：`409 PRICING_UNAVAILABLE / model price version unavailable`
- 根因：迁移中的 `model_price_versions` 没有 `updated_at` 列，SQL 必然失败。
- 影响：OpenAI/Anthropic 转发、计费、流式主链路全部阻断。
- 建议：删除查询中的 `updated_at`，或通过迁移显式补充该列并写入回归测试覆盖真实 PostgreSQL。

#### P0-02：`usage_requests` INSERT 列数与值数量不一致，用量审计和 Outbox 丢失
- 状态：Fixed（2026-12-06）
- 优先级：P0
- 位置：`internal/gateway/store.go`，`RecordUsage()`
- 实际日志：`ERROR: INSERT has more target columns than expressions (SQLSTATE 42601)`
- 影响：所有到达上游后的请求都无法写入 `usage_requests`、`request_logs` 和 Outbox；失败请求也没有审计，运营/对账/排障失真。
- 根因：INSERT 目标列为 38 个，VALUES 只有 `$1...$37`，缺少一个占位符。
- 建议：修正占位符；增加真实 DB 集成测试，断言成功、失败、流式、partial-success 均产生 usage 记录和 Outbox。

#### P0-03：计费 Commit 依赖尚未异步写入的 usage 记录，成功上游返回计费失败并泄漏冻结额度
- 状态：Fixed（2026-12-06）
- 优先级：P0
- 位置：`internal/gateway/relay.go` 与 `internal/quota/store.go`
- 复现：组织 Key 调用 mock 上游成功后，服务返回 `500 BILLING_ERROR`
- 根因：`Commit()` 先执行 `SELECT user_id FROM usage_requests WHERE request_id=$1`；但 `RecordUsage()` 是通过异步队列延迟写入的，此时记录不存在。
- 影响：用户已消费上游 token，但 DB 额度未扣减；冻结额度持续累积。即使 P0-02 修复，异步竞态仍会造成同一问题。
- 建议：把 usage 事实写入和额度 commit 放入同一事务边界，或 Commit 不回查 usage 表；失败时必须立刻释放冻结并上报可观测指标。

#### P0-04：个人 API Key 计费路径空指针 panic
- 状态：Fixed（2026-12-06）
- 优先级：P0
- 位置：`internal/gateway/relay.go:623`，`calculate()` 访问 `gatewayCtx.Contract.BillingMode`
- 复现：个人 Key 通过 mock 上游发起成功请求
- 实际：Gin Recovery 返回无 body 的 `500`；API 进程未退出，但该请求完全失败。
- 根因：只有组织 Key 会构造 `Contract`，个人 Key 的 `Contract` 为 nil。
- 建议：增加 nil guard；为个人 Key 明确 plan/billing selector；集成测试覆盖个人和组织 Key。

#### P0-05：组织合同余额/加油包同步被 ON CONFLICT 约束阻断
- 状态：Fixed（2026-12-06）
- 优先级：P0
- 位置：`internal/gateway/contract_store.go`，`balance_issue/package_issue/package_reset`
- 复现：`POST /internal/contract-events`，`event_type=balance_issue`
- 实际：`422`，`there is no unique or exclusion constraint matching the ON CONFLICT specification`
- 根因：唯一索引是表达式索引 `COALESCE(org_id,0)`，SQL 使用普通列列表 `(org_id,owner_type,...)` 无法匹配。
- 影响：合同系统无法可靠发放组织额度，专线网关商业闭环不可用。
- 建议：修改 ON CONFLICT 指向表达式索引，或建立可推断的普通唯一索引；为每个合同事件类型增加幂等集成测试。

### P1

#### P1-01：新模型价格发布接口绕过审批
- 状态：Open
- 优先级：P1
- 位置：`internal/app/api/catalog_handlers.go`，`publishCatalogPriceVersion()`；`internal/modelcatalog/store.go`，`PublishPriceVersion()`
- 复现：同一个 `ops` 账号创建 draft 后直接调用发布接口
- 实际：draft 立即变 active，`approved_by` 为空，旧 active 版本被 retired。
- 影响：违反 README/设计声明的“价格发布必须不同账号审批”，可单方面修改计费价格。
- 建议：发布前校验 `approved_by IS NOT NULL AND approved_by<>created_by`；审批与发布权限分离并补充安全测试。

#### P1-02：旧价格发布接口在存在 active 版本时必然 500
- 状态：Open
- 优先级：P1
- 位置：`internal/governance/store.go`，`PublishPriceVersion()`
- 复现：审批 seed 的 qwen-max draft 后调用 `/api/ops/price-versions/7/publish`
- 实际：先把 draft 改 active，触发 partial unique index 冲突，再尝试退役旧版本，事务回滚，接口 500。
- 建议：先 `FOR UPDATE` 锁定同模型旧 active 并置 retired，再激活新版本；发布接口统一到一套实现。

#### P1-03：seed 模型协议与 Anthropic channel binding 冲突，原生 Anthropic 请求不可用
- 状态：Open
- 优先级：P1
- 位置：`db/migrations/0010_ops_console_fixtures.up.sql`、`0013_model_channel_pricing.up.sql`
- 实际：`claude-3-5-sonnet.models.protocols` 只有 `openai_compatible`，但 binding 是 `anthropic`；`/v1/messages` 返回 `PROTOCOL_NOT_SUPPORTED`。
- 建议：模型协议必须描述入口协议能力；迁移 seed 同步更新为 `openai_compatible,anthropic`，并覆盖 `/v1/messages` 集成测试。

#### P1-04：channel base URL 语义冲突导致上游路径拼成 `/v1/v1/...`
- 状态：Open
- 优先级：P1
- 位置：`internal/gateway/adapter.go`、seed channel 数据
- 实际：seed base URL 已带 `/v1`，OpenAI adapter 又追加 `/v1/chat/completions`，Anthropic adapter 同理追加 `/v1/messages`。
- 影响：按当前 seed 路由到真实上游会打到错误路径或超时；测试中改为根地址后请求才到达 mock。
- 建议：明确 base URL 是 root 并迁移现有数据；或 adapter 智能处理已带 `/v1` 的 URL。推荐前者，避免隐式协议差异。

#### P1-05：客户控制台 API Key 页面的审计接口永远 403
- 状态：Open
- 优先级：P1
- 位置：`web/src/pages/APIKeys.tsx`、`internal/app/api/handlers.go`、`internal/identity/rbac.go`
- 实际：页面调用 `/api/operation-audits`，该接口要求 `audit:read`；`user` 角色没有该权限。
- 影响：客户 API Key 页面无法展示操作历史，控制台承诺功能不可用。
- 建议：给客户 Key 操作审计单独权限，或提供只过滤本人资源的 `/api/my/operation-audits`，并同步前端。

#### P1-06：`/api/finance-center` 的权限没有任何角色满足
- 状态：Open
- 优先级：P1
- 位置：`internal/app/api/handlers.go`、`internal/identity/rbac.go`
- 实际：接口要求 `finance:read`；外部 user 没有，ops 财务角色只有 `operations:finance:read`。
- 影响：页面存在但接口永远 403，属于死路由/权限模型漂移。
- 建议：确认该路由目标用户后统一权限命名，或删除不可达页面。

#### P1-07：合同事件失败未持久化为可追责事件，并向调用方暴露原始 SQL 错误
- 状态：Open
- 优先级：P1
- 位置：`internal/gateway/contract_store.go`、`internal/app/api/handlers.go`
- 实际：非法事件、约束冲突全部回滚，`contract_sync_events` 中查不到失败记录；响应直接返回 SQLSTATE/约束名。
- 影响：外部系统重试不可观测，失败事件可能反复丢失；内部错误细节泄漏。
- 建议：先插入 received 事件，再在独立事务/状态字段中记录 processing/failed/error；对外返回稳定业务错误码。

#### P1-08：Worker 将 Outbox 标记 published 但没有真实发布
- 状态：Open
- 优先级：P1
- 位置：`internal/app/worker/runner.go`
- 实际：pending 事件被直接 `MarkOutboxPublished`，代码注释称 Kafka 从该边界发布，但没有 Kafka producer、ack、失败重试或死信。
- 影响：DB Outbox 语义失真；进程崩溃或 Kafka 不可用时事件丢失，运营指标 `mq_lag=0` 不可信。
- 建议：实现 Kafka/HTTP dispatcher，只有外部确认后才 published；失败增加 attempts/backoff/dead_letter。

#### P1-09：Anthropic 流式异常结果可为空且 handler 解引用 nil
- 状态：Open
- 优先级：P1
- 位置：`internal/app/api/handlers.go:950`、`internal/gateway/relay.go`
- 复现：`/v1/messages` stream 已输出部分 chunk 后，服务返回无 `Error` 的 Result。
- 实际：handler 访问 `result.Error.Message`，Gin Recovery panic，客户端在部分 SSE 后收到异常结束。
- 建议：所有流式 Result 必须区分“已开始写入”与“未写入”；错误通过 SSE error/event 或 trailer 语义处理，handler 增加 nil guard。

#### P1-10：登录无失败限流/锁定
- 状态：Open
- 优先级：P1
- 位置：`internal/app/api/handlers.go`、`internal/identity/store.go`
- 影响：可对 `/api/auth/login` 持续爆破内部和外部账号。
- 建议：按账号+IP+surface 做递增延迟/锁定和告警，高危内部账号可加 MFA。

#### P1-11：readiness 是静态 pass，健康检查只做 TCP
- 状态：Open
- 优先级：P1
- 位置：`internal/app/api/router.go`、`internal/health/health.go`
- 实际：`/internal/ready` 永远 `{"status":"pass"}`；Postgres 只 Ping/TCP，Kafka 只 TCP，不验证 topic/权限/acks。
- 影响：依赖半可用时实例仍会被加入生产流量。
- 建议：readiness 覆盖 DB migration/schema、Redis command、Kafka metadata/producer 状态；区分 liveness/readiness。

### P2

#### P2-01：限流错误码/响应头与 README 不一致
- 实际：README 写 `rate_limit_exceeded`，接口返回 `RATE_LIMIT`；429 缺少 `Retry-After`、`X-RateLimit-*`。
- 建议：定义统一错误码 enum，补响应头与契约测试。

#### P2-02：API Key 允许配置不存在的模型
- 实际：`allowed_models:["not-a-model"]` 创建成功。
- 建议：创建/更新时校验当前 active model，或至少返回警告；避免客户配置后才发现不可用。

#### P2-03：`rate_limit_per_minute=0` 因 `omitempty` 被默认值吞掉
- 实际：请求传 0 创建成功，系统落库 60。
- 建议：区分“未传/显式 0”；显式 0 应校验失败或定义为无限并文档化。

#### P2-04：SSE 响应 Content-Type 是 `text/plain`
- 实际：流式接口返回 `Content-Type: text/plain; charset=utf-8`。
- 影响：不符合 `text/event-stream` 约定，代理/SDK 可能误判。
- 建议：在开始流式输出前固定 Content-Type、禁用缓冲，并输出必要 CORS/cache 头。

#### P2-05：请求日志不支持团队范围，但接口/前端语义存在 `team`
- 实际：`scope=team` 被忽略，始终按 `user_id` 查询。
- 建议：明确个人/组织管理员/成员可见范围；组织范围必须通过 `org_users` 强制隔离。

#### P2-06：会话 token 返回 JSON 并存 localStorage
- 风险：XSS 可直接窃取长期 24h token；无法利用 HttpOnly cookie 缓解。
- 建议：控制台使用 HttpOnly/SameSite cookie 或短期 access token + refresh rotation；必要时保留 API token 但降低生命周期。

#### P2-07：内部接口 token 比较非常量时间，反向代理下 loopback 判断有暴露风险
- 位置：`internal/app/api/handlers.go`，`registerInternalRoutes()`
- 建议：使用 `crypto/subtle.ConstantTimeCompare`；生产强制 token；明确信任代理模型，禁止依赖 RemoteAddr 判断 loopback。

#### P2-08：限流发生在额度冻结之后
- 实际：被限流前已做 DB quota reservation/freeze，随后再释放。
- 影响：高并发下放大 DB/Redis 写入和冻结记录；限流应是前置准入。
- 建议：顺序调整为认证/路由/价格预检 -> 限流 -> 额度冻结 -> 上游。

#### P2-09：价格版本列表把 published_at 同时扫描到 approved_at/published_at
- 位置：`internal/governance/store.go`，`ListPriceVersions()`
- 影响：老运营接口返回的 `approved_at` 实际是发布时间，审计展示错误。
- 建议：查询 `approved_at,published_at` 两个真实列。

#### P2-10：模型列表不校验价格/路由可用性
- 实际：`/v1/models` 会返回实际无法路由或无价格版本可用的模型。
- 建议：列表 join active binding + active/effective price，或在模型对象中返回 `deployable=false` 供客户端提示。

## 4. 设计见解与整改建议

1. **计费事务边界需要重做**  
   当前流程是“冻结 -> 上游 -> 异步写 usage -> commit”。commit 又回查 usage，必然产生分布式时序问题。建议以 `usage_requests` 为本地事实：上游前写入 `pending`，上游结束在同一事务中写结果并 commit/release quota，再投递 Outbox。

2. **合同事件必须有“先持久化、后处理”的状态机**  
   `received -> processing -> processed/failed/retry/dead_letter` 应落库。参数校验失败也要保留事件，方便上游补偿和对账。

3. **治理审批应只有一个状态机实现**  
   目前 `governance.Store` 和 `modelcatalog.Store` 各有一套价格版本发布逻辑，老接口 broken、新接口绕过审批。应统一 approve/publish/rollback 流程、权限、审计和 active 唯一处理。

4. **渠道配置应与 HTTP path 规则明确解耦**  
   channel 只保存 root/base URL、协议、加密密钥和区域；adapter 统一负责完整 path。迁移现有 `/v1` 数据时必须提供兼容策略。

5. **错误码需要作为公共契约管理**  
   README、网关错误码、限流响应头、管理接口 `code/message` 目前各自漂移。建议建立共享错误类型/OpenAPI，并在 CI 中对文档示例断言。

6. **生产部署文档与实现存在差距**  
   README 要求生产显式配置 Kafka 并验证 `acks=all`，但 Worker 只会本地标记 published。上线前必须补齐真实 MQ 交付、失败重试、死信和延迟指标。

7. **可观测性不应依赖通用日志**  
   关键路径需要结构化指标：`usage_write_failed`、`billing_commit_failed`、`quota_freeze_leak`、`contract_event_failed`、`outbox_publish_failed`、`upstream_route_unavailable`。当前部分错误只打日志，业务接口可能表现为空 500。

## 5. 建议准入顺序

1. 先修 P0-01 到 P0-05，恢复网关最小可用闭环。
2. 用真实 PostgreSQL 集成测试覆盖：
   - 个人/组织 Key 非流式与流式；
   - 上游成功、失败、取消、partial success；
   - usage、request log、billing transaction、Outbox 四者一致；
   - frozen 扣减/释放无泄漏。
3. 修复审批/发布与合同事件，补安全回归。
4. 统一错误码、SSE 头和限流头。
5. 实现 Kafka Outbox 后，再执行容量压测与故障演练。

## 6. P0 修复与验证记录（2026-12-06）

| Issue | 修复方式 | 验证结果 |
|---|---|---|
| P0-01 | 从活跃价格查询中移除不存在的 `updated_at` 列 | 真实 PostgreSQL 上 `/v1/chat/completions` 不再返回 `PRICING_UNAVAILABLE`，成功返回上游响应 |
| P0-02 | `usage_requests` INSERT 占位符补齐为 `$38`；usage 队列满时改为 inline 兜底持久化 | 成功请求产生 `usage_requests`、`request_logs`、Outbox；失败请求同样产生失败 usage/outbox |
| P0-03 | `quota.Reservation` 携带 `UserID`；`Commit()` 不再回查尚未异步写入的 usage 记录，必要回退通过 API Key 取 user_id | 个人/组织请求成功后 `billing_transactions=committed`、额度扣减正确、frozen=0；`Idempotency-Key` 重放返回 409 且不重复扣减 |
| P0-04 | `calculate()` 通过 `billingMode()` 处理个人 Key 没有 Contract 的场景；新增单元测试 | 个人 Key 非流式与 SSE 流式均返回 200，并正确 committed |
| P0-05 | 新增迁移 `0015_contract_quota_upsert_index`，为组织额度 identity 建立非部分唯一索引 | `balance_issue` 和 `package_issue` 返回 200；重复 event 幂等，额度只发放一次 |

### 回归证据摘要

- `go test ./...`：通过。
- `make build`：Go API/Worker 与前端构建通过。
- 真实 PostgreSQL + 本地 mock 上游：
  - 个人 Key 非流式：HTTP 200，`usage_requests.billing_status=committed`，`billing_transactions.status=committed`，Outbox pending。
  - 个人 Key SSE：HTTP 200 并输出完整 chunks，最终 `status=success`、`billing_status=committed`。
  - 组织 Key 非流式：HTTP 200，额度从 5,000,000,000 扣到 4,995,500,000，frozen=0。
  - `Idempotency-Key` 重放：HTTP 409，usage/transaction 均只有 1 条。
  - `balance_issue` 首次处理后余额 123,000,000；重复 replay 后仍为 123,000,000。
  - `package_issue` 处理后余额 456,000,000。
- 集成测试数据已清理；迁移 `0015_contract_quota_upsert_index` 保留。

### 遗留事项

以上只修复 P0。报告中的 P1/P2（例如价格审批绕过、Anthropic seed 协议冲突、channel base URL 语义、SSE Content-Type、Worker Outbox 假发布等）仍需继续处理。
