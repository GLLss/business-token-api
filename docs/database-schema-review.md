# 数据库表设计评审（PostgreSQL，迁移 0001–0021）

> 评审时间：2026-12-09（同日整改：0022–0024 已落地，状态见各条目标注）
> 范围：`db/migrations/*.up.sql` 全部 21 个迁移 + `internal/` 中的实际读写路径。
> 结论口径：✅ 合理 / ⚠️ 有条件合理 / ❌ 需整改。

## 1. 总体结论

整体设计成熟度较高：计费内核（`quota_accounts` + 冻结记录 + 幂等事务 + Outbox）、版本化定价/套餐、双轨成本落库、JSONB 快照审计、部分索引与复合外键等都是正确且偏企业级的做法。

评审后同日完成整改（迁移 0022–0024）：

1. ~~财务事实的级联删除风险（P0-1）~~ → **已修复**：历史表外键改 RESTRICT / SET NULL。
2. ~~治理读遗留死表（P0-2）~~ → **已修复**：治理查询切 canonical 表，遗留五表已 DROP（0023）。
3. 合同概念移除（0024）：客户余额与订阅由业务系统同步；新增 `org_coding_plan_subscriptions` / `org_token_plan_subscriptions` 记录表，每组织每类型仅一条 active。

| 域 | 表数（活跃） | 评价 |
|---|---|---|
| 身份与会话 | 5（users, internal_users, sessions, internal_sessions, api_keys） | ✅ 分表分 Session 合理 |
| 组织与订阅 | 10（organizations, org_users, org_access_rules, org_settings, risk_controls, entitlement_sync_events, seat_bindings, seats, org_coding_plan_subscriptions, org_token_plan_subscriptions） | ✅ 订阅分表 + 单 active 约束 + 同步幂等 |
| 计费内核 | 4（quota_accounts, quota_frozen_records, billing_transactions, outbox_events） | ✅ 设计优秀；外键已去 CASCADE（0022） |
| 用量与日志 | 3（usage_requests, request_logs, request_state_events） | ⚠️ 双写放大（P1-2 未整改，见下） |
| 定价 | 6（models, channels, model_channel_bindings, model_price_versions, ratio_versions, ratio_schedules, holiday_*, mcp_tools） | ✅ 版本化 + 审批 + 快照，合理 |
| 套餐 | 4（plans, plan_versions, plan_version_models, plan_version_seat_templates） | ✅ 不可变版本正确 |
| 运营治理 | 9（operation_audits, alert_*, notifications, reconciliation_*, config_versions, runtime_config_snapshots） | ✅ 全部读 canonical 表 |
| 财务订单 | 2（billing_orders, recharges） | ✅ |
| 遗留已弃用 | 0003 旧账本 5 张 + 0005 旧权益 5 张 + contracts 等（0020/0023/0024 已 DROP） | ✅ 已清理 |

## 2. 设计亮点（保持现状）

1. **统一微单位整数计费**：`micro_credits` / `micro_yuan` 全 BIGINT，避免浮点；CHECK 非负约束完备。
2. **最终事实 + 热缓存分工清晰**：`quota_accounts` 为唯一权威余额，Redis 仅做原子冻结/扣减，`HSETNX` 水合 + 负值修复 + Worker 过期释放兜底。
3. **幂等三层闭环**：请求级 `usage_requests.idempotency_key` 唯一、结算级 `(request_id,billing_type)` + `idempotency_key` 唯一 + `ON CONFLICT DO NOTHING`、事件级 `event_id` 唯一。
4. **复合外键做成员关系**：`api_keys(user_id,org_id) → org_users(user_id,org_id)`、`(seat_id,org_id) → seats(id,org_id)` 在数据库层强制“Key 属主必须是该组织成员/席位属主”，比应用层校验可靠。
5. **部分唯一索引表达业务不变量**：每模型单一 active 价格版本、每用户单一 active 订阅（遗留）、组织单 admin、Outbox unpublished 扫描索引、pending/uncertain 结算队列索引。
6. **版本化 + 双账号审批 + 快照**：`model_price_versions`、`plan_versions`、`ratio_versions` 均不可变发布；每请求落 `price_snapshot` / `ratio_snapshot` / `route_snapshot` / `quota_allocations` JSONB，支持审计与争议重放。
7. **Outbox 结构标准**：`event_id` 幂等、`available_at` 支持退避、partial index 支持高效扫描、status 含 dead_letter。
8. **TEXT + CHECK 枚举**：比原生 ENUM 更易演进，全部枚举均有 CHECK 约束兜底。
9. **跨周期权益用 `(owner, source, period_key)` 唯一**：周期包天然幂等 upsert（0015 专门补了非表达式唯一索引修复 ON CONFLICT 问题）。
10. **0001 拆分内外账号**：`internal_users` / `users` + 独立 Session 表，角色 CHECK 限定三种运营角色，边界清楚。

## 3. 问题清单

### P0-1 ✅ 已修复（0022_p0_integrity）— 财务事实可被级联删除

**证据**（0012）：

- `usage_requests.user_id / org_id / api_key_id` 均为 `REFERENCES … ON DELETE CASCADE`；
- `billing_transactions.org_id / user_id` 同为 CASCADE；
- `request_logs.user_id / api_key_id`（0002 起）为 CASCADE。

**影响**：删除一个用户、组织或 API Key 会**连带销毁全部计费流水与用量记录**，破坏财务/审计事实，也与 `operation_audits` 永久留存的设计目标矛盾。配额账户 `quota_accounts.org_id` CASCADE 同样会删账本。

**整改（已落地 0022）**：

- usage_requests / billing_transactions / request_logs：user_id、api_key_id → `RESTRICT`；org_id → `SET NULL`（保留流水）；
- quota_accounts、quota_frozen_records：org_id → `RESTRICT`；
- billing_orders：user_id → `RESTRICT`；
- `reconciliation_differences.user_id` 改为可空（组织级冻结泄漏无直接用户）。

### P0-2 ✅ 已修复（0023_drop_legacy_ledger + 治理代码切换）— 治理/对账/告警读取遗留死表

**证据**：

- 0003 遗留栈 `usage_events` / `usage_outbox` / `ledger_entries` / `frozen_reservations` / `compensation_tasks` **在 Go 代码中已无任何写入方**（网关路径写 `usage_requests` / `outbox_events` / `billing_transactions` / `quota_frozen_records`）；
- 但 `internal/governance/store.go` 仍在读：告警指标取 `usage_events`、系统健康取 `usage_events.status='pending'` 计数与 `usage_outbox` 积压、对账 `missing_usage` 用 `request_logs LEFT JOIN usage_events`、`missing_billing` / `frozen_leak` 用旧表。

**影响**：新请求永远没有 `usage_events` 行 → 每条成功请求都会被对账记为 `missing_usage` 差异；告警额度指标与 MQ 积压指标永远为 0/失真。对账冲正审批流程建立在失真数据上。

**整改（已落地）**：

- `Analysis`/额度告警改读 `usage_requests`；系统健康 pending 计数改 `usage_requests.billing_status`，MQ lag 改 `outbox_events.status='pending'`；
- 对账三条规则切 canonical：`missing_usage`（request_logs vs usage_requests）、`missing_billing`（usage_requests pending/uncertain 无 committed billing_transactions）、`frozen_leak`（quota_frozen_records held 过期，user 经 api_keys 关联）；
- 冲正落 `outbox_events`（billing.reversal 事件）替代遗留 compensation_tasks；
- 0023 迁移 DROP 遗留五表，down 迁移可按 0003 原样重建。

### P1-1 ✅ 已随合同移除而消解 — 活跃合同唯一约束（已废弃）

**证据**：`contracts` 仅有 `contract_no UNIQUE`，无 `(org_id) WHERE status='active'` 部分唯一索引；而 `identity.AuthenticateGatewayKey` 用 `LEFT JOIN contracts c ON c.org_id=o.id AND c.status='active' …` 且 `QueryRow` 单行扫描。

**处置**：0024 移除 `contracts` 表后此风险消失。替代约束已落地：

```sql
CREATE UNIQUE INDEX org_coding_plan_active_unique ON org_coding_plan_subscriptions(org_id) WHERE status='active';
CREATE UNIQUE INDEX org_token_plan_active_unique   ON org_token_plan_subscriptions(org_id) WHERE status='active';
```

订阅同步（`coding_plan_subscribe` / `token_plan_subscribe`）在 upsert 前将同类型旧 active 记录置 expired，"最新同步生效"由应用层保证且与唯一索引闭环。

### P1-2 ⚠️ `request_logs` 与 `usage_requests` 双写放大

**证据**：`gateway/store.go RecordUsage` 在同一事务内 INSERT 两表，两表字段高度重叠（model、token 细分、成本、状态、快照）；`usage.Store.Report` 读 `request_logs`，`accounting/gateway` 读 `usage_requests`。

**影响**：写路径每次请求多一份全量行（含 JSONB），高峰期放大 WAL 与体积；两表列演进已开始分叉（cache_write、model_snapshot 只在 usage_requests），长期必然漂移。

**建议**（二选一）：

- **推荐**：`request_logs` 降级为异步投影/物化视图（Worker 从 `usage_requests` 生成），网关事务只写 `usage_requests`；报表层逐步切读 usage_requests；
- 或保留双写但明确 `request_logs` 为“面向控制台的宽表”，去掉与其无关的列，监控两表计数一致性。

### P1-3 ⚠️ Redis 与 PG 冻结双写的漂移窗口

**证据**：`DBStore.Freeze` 先 Redis Lua 冻结、后逐账户 UPDATE `quota_accounts.frozen_micro_credits`（非同一事务）；进程在两步间崩溃则 Redis frozen > DB frozen。`LoadAccounts` 仅 `HSETNX` 水合与负值修复，不校正一般漂移；`ExpireReservations` 只兜底过期的 held 记录。

**影响**：小概率出现 Redis 可用额度偏小（拒绝服务偏保守）或 frozen 统计失真；对账目前覆盖不到此差异。

**建议**：

- Worker 增加周期校准：按 `quota_frozen_records` 聚合各账户 held 总额，与 `quota_accounts.frozen_micro_credits` 比对，差异修正（以 DB 聚合为准）；
- 或 Freeze 改为“先 DB 冻结记录（含状态 held）→ Redis 失败则立即补偿释放”的顺序并保留现有过期兜底（当前顺序已接近，补一条对账即可）。

### P1-4 ⚠️ 多态外键无引用完整性

**证据**：`quota_accounts.owner_type/owner_id`、`quota_frozen_records.owner_type/owner_id`、`operation_audits.actor_user_id/target_user_id`、`reconciliation_differences.user_id` 等。

**影响**：脏 owner_id 不会报错（如删除席位后 seat 配额账户悬挂）。

**建议**：接受多态模式但增加周期校准 SQL（owner 存在性检查），或对 owner_type='seat' 用可空 `seat_id` 真实外键替代 owner_id（表已有 seat_id 列，建议统一）。

### P1-5 ⚠️ `billing_orders` / `recharges` 与 `quota_accounts` 的一致性无约束

**证据**：充值落账（commercial store）向 `quota_accounts` 插 balance 账户，但 `recharges` 状态与账本入账无外键/幂等键关联（`external_id` 无唯一约束）。

**影响**：外部支付回调重放可能重复入账，取决于应用层幂等实现。

**建议**：`recharges.external_id` 加 UNIQUE；落账入 `quota_accounts` 时以 recharge id 作为 `source_id` 幂等键（当前 `source_id='balance:user:<id>'` 固定值靠 upsert 也能防重，但金额累加路径需确认）。

### P2-1 ⚠️ 大表无分区与保留策略

usage_requests / request_logs / billing_transactions / outbox_events / request_state_events / operation_audits 按 created_at 无限增长；`usage_requests_created_idx`（0011）与 pending 部分索引只能缓解查询。建议：按月 RANGE 分区 + 保留策略（如明细 12 个月、聚合归档），Outbox 已发布行定期清理。

### P2-2 ⚠️ 冗余索引

- `quota_accounts` 同时存在表达式唯一索引 `COALESCE(org_id,0)…`（0012）与非表达式唯一索引（0015）：前者已无用武之地（ON CONFLICT 目标已改为普通列），建议确认无依赖后 DROP，省一份写放大；
- `org_users` PK `(org_id,user_id)` + `UNIQUE(user_id,org_id)` 重复表达同一事实，后者仅为支撑 FK 方向，可接受但应注释说明。

### P2-3 ⚠️ 命名与语义杂音

- `api_keys.idempotency_key` 列在代码中无读取方（唯一约束存在），疑似死列，建议删除或补注释说明用途；
- `plans` 既是产品目录又保留 `billing_mode`/`overflow_policy` 冗余列（真实值在 plan_versions），建议注释声明“以 plan_versions 为准”；
- `users` 表的 `rate_limit_*` 列在组织 Key 场景被组织列覆盖（取 LEAST），语义上建议注释。

### P2-4 ⚠️ 会话表无过期清理索引/任务

`sessions` / `internal_sessions` 仅 PK（token_hash）与 `expires_at`，无过期清理任务与索引；长期运行会积累失效会话。建议 Worker 增加定期 `DELETE WHERE expires_at < now()`（token_hash 主键扫描即可，无需新索引，但需任务化）。

### P2-5 ⚠️ 单 admin 组织限制需业务确认

`org_users_single_admin_idx` 强制每组织最多 1 个 admin。B2B 场景通常需要多管理员；若为有意设计（客户中心交接模型）应在文档声明，否则建议放宽为允许多 admin。

### P2-6 ✅（可保持）TEXT CHECK 枚举与 JSONB

TEXT+CHECK 与 JSONB 快照均为合理选择；仅需监控快照行宽（price/ratio/route snapshot + quota_allocations 叠加后单行可达数 KB），建议报表聚合时避免 SELECT *。

## 4. 表清单（活跃）

| 域 | 表 |
|---|---|
| 身份 | users, internal_users, sessions, internal_sessions, api_keys |
| 组织与专线 | organizations, org_users, org_access_rules, org_settings, risk_controls |
| 合同 | contracts, contract_sync_events |
| 套餐 | plans, plan_versions, plan_version_models, plan_version_seat_templates |
| 席位 | seats, seat_bindings |
| 计费内核 | quota_accounts, quota_frozen_records, billing_transactions |
| 用量 | usage_requests, request_logs, request_state_events |
| 定价 | models, channels, model_channel_bindings, model_price_versions, ratio_versions, ratio_schedules, holiday_calendars, holiday_dates, ratio_schedule_calendars, mcp_tools |
| 事件 | outbox_events, runtime_config_snapshots |
| 运营 | operation_audits, alert_rules, alert_events, notifications, reconciliation_runs, reconciliation_differences, reconciliation_approvals, config_versions, routing_rules(遗留读), model_channels(遗留) |
| 财务订单 | billing_orders, recharges |
| 遗留（已 DROP，0023） | usage_events, usage_outbox, ledger_entries, frozen_reservations, compensation_tasks |

0020 已 DROP：balances, user_subscriptions, plan_entitlements, entitlement_balances, booster_packs, seat_quotas, model_prices。

## 5. 整改进度

| 项 | 状态 | 载体 |
|---|---|---|
| P0-1 级联删除 | ✅ 已修复 | 0022_p0_integrity |
| P0-2 治理读遗留表 | ✅ 已修复 | 0023_drop_legacy_ledger + governance 代码 |
| P1-1 活跃合同唯一性 | ✅ 消解（合同移除，订阅单 active 索引） | 0024_customer_subscriptions |
| P1-2 request_logs 双写 | ⏳ 未整改 | 建议 request_logs 投影化 |
| P1-3 冻结对账校准 | ⏳ 未整改 | 建议 Worker 增加校准任务 |
| P1-4 多态外键 | ⏳ 观察项 | 周期校准 SQL |
| P1-5 充值幂等 | ⏳ 未整改 | recharges.external_id 唯一 |
| P2 分区/保留/索引/死列/会话清理 | ⏳ 未整改 | 后续版本 |
