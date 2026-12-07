# Phase 2：专线网关计费与控制补齐执行计划

> 依据：《专线网关：计费与控制技术方案.pdf》（40 页）与当前代码库差距分析（2026-12-07）。
> 性质：分期执行计划，每期可独立开发、独立提交、独立验收，允许分多次实现。
> 基线分支：`codex/internal-ops-platform`（基线提交 `4c1506a`）。

---

## 0. 背景与总体结论

Phase 1（Feature 01-14）完成了网关转发、统一 credits 计费、预扣冻结、组织/席位/Key 三层限流、模型路由、价格版本化审批、合同事件同步、对账等骨架，测试与构建均可通过。

但对照 PDF 技术方案，**运营闭环存在系统性缺口**：

| PDF 模块 | 要求 | 当前状态 |
|---|---|---|
| §9.2 套餐管理 | 创建三种计费模式套餐、配置限流/模型范围/有效期/Coding Plan 多周期额度/超额策略/加油包、变更与续费 | `plans` 表存在但为旧用户级体系；运营 API 仅 `GET /ops/plans` 只读；无前端页面；合同未关联套餐；`planSelector` 传的是计费模式字符串而非套餐代码 |
| §9.3 / §4.4 倍率管理 | 全局/模型/组织/套餐/席位类型/场景倍率，生效时间、生效范围、调整审批 | `ratio_versions` 表完整、运行时会连乘，但**无任何运营 API 与前端**，全库仅迁移时插入一条 global 1.0 |
| §4.4 场景倍率 | 峰谷控制：周末 0.5 倍、工作日 1.2 倍、下班时间 0.8 倍 | 完全未实现。`Ratios()` 只按整段 `effective_at~expires_at` 过滤；`scene` 固定传 `"chat"`；无时段/周几/节假日/时区判定 |
| §5.3 席位订阅 | 席位授权、席位额度、席位限流、Coding Plan 5 小时/周/月公平使用 | `seats` 表有类型与绑定，但 `seat_issue` 不生成 `quota_accounts` 席位额度（`source_type='seat_quota'` 全库无写入路径）、不写席位限流（鉴权时全为 0）；席位额度走旧 `seat_quotas` 硬编码表，双轨脱节 |
| §9.1 组织管理 | 签约套餐、开通专线、配置白名单、暂停/恢复 | 组织可创建、成员可管理，但暂停/恢复、限流编辑、白名单编辑均无 API；`risk_controls` 仅记录文本不联动组织状态 |
| §8.2.6 告警 | 余额阈值、套餐到期、额度耗尽、席位额度、限流持续命中等 | 仅 4 个用户级指标，且 `credit_usage` 实际统计 total_tokens 而非 credits |
| §7.2 / §10.6 预扣与消息 | 预扣安全系数、MQ 真发布 | 估算仅 `len/4+max_tokens` 无安全系数；Outbox 只本地标记 published 未接 Kafka |

**总体策略**：先把"已有引擎的方向盘装上"（倍率管理、峰谷倍率），再补"商业主线的断裂点"（套餐、席位），最后补运营动作、告警与可靠性。价格/倍率版本化、审批、快照原则全程保持不变。

---

## 1. 分期总览

| 期 | 主题 | 优先级 | 估时 | 依赖 |
|---|---|---|---|---|
| M1 | 倍率管理运营闭环 | P0 | 1.5 人日 | 无 |
| M2 | 峰谷 / 时段 / 节假日倍率引擎 | P0 | 2.5 人日 | M1 |
| M3 | 套餐模型重构与运营管理 | P0 | 4 人日 | M1 |
| M4 | 席位权益与 Coding Plan 落地 | P0 | 3.5 人日 | M3 |
| M5 | 组织运营动作与限流配置 | P1 | 2 人日 | M3 |
| M6 | 商业告警闭环 | P1 | 2 人日 | M3/M4 |
| M7 | 可靠性补齐（Kafka / 预扣系数 / 用量回传） | P1 | 2.5 人日 | 无 |
| M8 | 配置快照发布与网关原子加载 | P2 | 3 人日 | M1/M3/M5 |

依赖关系：

```text
M1 倍率管理
  ├─ M2 峰谷倍率引擎
  └─ M3 套餐模型重构
       ├─ M4 席位权益落地
       │    └─ M6 商业告警
       └─ M5 组织运营动作
            └─ M8 配置快照
M7 可靠性补齐（独立，可穿插）
```

每期交付门禁（全局统一，下文不再重复）：

1. `make test` 全部通过（Go + Vitest）。
2. 涉及数据库时：`migrate up → down → up` 实测通过，down 脚本必须可逆。
3. 涉及计费时：新增回归测试必须断言"历史账单快照不受新配置影响"。
4. 涉及运营写操作时：必须落 `operation_audits`，并验证 RBAC 403。
5. 每期一个独立 commit（或 PR），提交信息格式 `feat(scope): ...`。

---

## 2. M1：倍率管理运营闭环

### 目标

让运营人员在后台可以创建、审批、发布、回滚 `ratio_versions`，补齐 PDF §9.3 的最小闭环。**本期内 ratio 引擎已存在，只缺管理面。**

### 范围

- In Scope：倍率列表 / 创建 / 审批 / 发布 / 禁用 / 回滚；按 scope 与状态筛选；审计。
- Out of Scope：峰谷时段规则（M2）、套餐 selector 真实化（M3）。

### 数据库

无新表。`ratio_versions` 现有结构已满足（scope_type / selector / org_id / ratio_micro / status / effective_at / expires_at / created_by / approved_by）。

可选补充列（低风险）：

```sql
ALTER TABLE ratio_versions
  ADD COLUMN IF NOT EXISTS reason TEXT NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS remark TEXT NOT NULL DEFAULT '';
```

状态机沿用：`draft → approved → active → disabled / rolled_back`。

约束校验：

- 同一 `(version, scope_type, selector, COALESCE(org_id,0))` 仅一条非终态（现有唯一索引已覆盖）。
- 发布前必须有 `approved_by`（双人审批：提交人 ≠ 审批人）。

### 后端任务

- `internal/governance/store.go` 新增：
  - `ListRatioVersions(ctx, scope, status, orgID)` —— 分页/筛选，联表显示创建人/审批人姓名。
  - `CreateRatioVersion(ctx, actorID, RatioVersionInput)` —— 写 draft。
  - `ApproveRatioVersion(ctx, approverID, id)` —— 校验提交人≠审批人，draft→approved。
  - `PublishRatioVersion(ctx, actorID, id)` —— approved→active；旧 active 同 key 自动置 disabled（版本化切换）。
  - `DisableRatioVersion / RollbackRatioVersion`。
- `internal/app/api/handlers.go` 注册路由（挂到 `registerOperationsRoutes`）：
  - `GET  /ops/ratio-versions`
  - `POST /ops/ratio-versions`（`operations:price:submit`）
  - `POST /ops/ratio-versions/:id/approve`（`operations:price:approve`）
  - `POST /ops/ratio-versions/:id/publish`（`operations:price:publish`）
  - `POST /ops/ratio-versions/:id/disable`
  - `POST /ops/ratio-versions/:id/rollback`
- 每个写操作落审计：`resource_type='ratio_version'`，detail 记录 scope/selector/新旧倍率。

### 前端任务

- `web/src/ops/OpsFinance.tsx` 增加第三个 tab：`ratios`（倍率管理），或独立 `OpsRatios.tsx`（推荐，页面会随 M2 变大）。
- 列表列：版本、scope（全局/模型/组织/套餐/席位/场景）、selector、倍率（×1.00）、生效起止、状态、提交人、审批人。
- 操作：新建 Drawer（scope 联动 selector 输入：model 填模型名、org 选组织…）、审批确认、发布确认、回滚确认。
- 复用 `Modal / Drawer / StatusTag / useOpsRequest / useToast`。

### 运行时验证

- 集成测试：插入 `model` scope 倍率 0.8 并发布后，`pricing.Calculate` 输出的 `final = base × 0.8`；`usage_requests.ratio_snapshot` 记录该版本。

### 验收标准

- [ ] 运营后台可见倍率列表，能完成"创建→审批→发布"全流程。
- [ ] 提交人无法审批自己的版本（403/409）。
- [ ] 发布新版本后旧版本自动失效，网关下一请求即用新倍率。
- [ ] 历史请求的 `ratio_snapshot` 不被回滚/发布影响。
- [ ] `make test` 与迁移验证通过。

### 涉及文件

`internal/governance/store.go`、`internal/governance/models.go`、`internal/app/api/handlers.go`、`web/src/ops/OpsFinance.tsx`（或新增 `OpsRatios.tsx`）、`web/src/ops/ops.css`、`web/src/ops/types.ts`。

### 风险

- 唯一索引对 `version` 字符串的生成规则需明确：建议 `ratio-v{max+1}` 或 `ratio-{scope}-{seq}`。
- `scope='plan'` 本期可创建但运行时 selector 语义要到 M3 才正确，页面上应标注"套餐倍率将在 M3 后生效"。

### 完成记录

- **状态**：已完成（2026-12-07，M1 第 1 次实施）。
- **实现**：迁移 `0016_ratio_version_reason`（reason/remark 列）；`governance.Store` 六个生命周期方法（List/Create/Approve/Publish/Disable/Rollback，发布时同 key 旧 active 自动置 disabled，回滚恢复上一版本）；六个运营 API（GET/POST `/ops/ratio-versions` + approve/publish/disable/rollback，权限沿用 `operations:price:*`，写操作全部审计）；三类运营角色菜单新增"倍率管理"；新增 `OpsRatios.tsx` 前端页（列表/筛选/导出/新建/审批/发布/停用/回滚，双人审批与版本不可变提示）。
- **验证证据**：
  - `go test ./internal/governance -run TestRatioVersionLifecycle`（真实 PostgreSQL）：draft→自审批 409→他人审批→发布→旧版本自动 disabled→回滚恢复上一版本→列表含审批人姓名，全部断言通过。
  - `go test ./internal/pricing -run TestActiveModelRatioAffect Calculation`（真实 PostgreSQL）：active model 0.8 倍率进入 `Ratios()` 结果，`Calculate` 输出 `final = base × 1.0 × 0.8`，快照保留倍率。
  - HTTP 冒烟（18080 实例）：super 创建 → 自审批 409 → ops 审批 → 发布 active → active 列表返回，全链路通过后已清理冒烟数据。
  - 迁移 `up → down → up` 两轮循环通过；`make test`（Go + Vitest）通过；`go vet ./...` 通过；`npm run build` 通过。

---

## 3. M2：峰谷 / 时段 / 节假日倍率引擎

### 目标

实现 PDF §4.4"场景倍率：峰谷控制，周末 0.5 倍、工作日 1.2 倍、下班时间 0.8 倍"，支持**时段、周几、节假日、组织时区**四维判定，且账单可解释。

### 设计决策（关键）

**倍率事实源仍是 `ratio_versions`**（版本化、审批、快照）。新增的 `ratio_schedules` 只负责"请求时刻 → scene 标签"的解析，不直接携带价格倍率。这样：

1. 审批与版本化管理复用 M1 全链路；
2. 历史账单快照继续记录 `ratio_version`；
3. schedule 命中信息额外记入快照，解释"为什么这条请求按峰倍率计"。

### 数据库

```sql
-- 时段→场景规则
CREATE TABLE ratio_schedules (
    id BIGSERIAL PRIMARY KEY,
    name TEXT NOT NULL,
    scope_type TEXT NOT NULL CHECK (scope_type IN ('global','org')),
    org_id BIGINT REFERENCES organizations(id) ON DELETE CASCADE,
    scene TEXT NOT NULL,                        -- 命中后选择的场景标签，如 peak/off_peak/weekend/holiday
    timezone TEXT NOT NULL DEFAULT 'Asia/Shanghai',
    days_of_week SMALLINT[] NOT NULL DEFAULT '{1,2,3,4,5}',  -- 0=周日 … 6=周六
    start_time TIME NOT NULL DEFAULT '09:00',
    end_time TIME NOT NULL DEFAULT '18:00',     -- end < start 表示跨午夜时段
    priority INTEGER NOT NULL DEFAULT 100,      -- 数值越小优先级越高；节假日规则建议 priority=10
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active','disabled')),
    effective_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT ratio_schedule_scope_check CHECK ((scope_type='global' AND org_id IS NULL) OR (scope_type='org' AND org_id IS NOT NULL))
);
CREATE INDEX ratio_schedules_lookup_idx ON ratio_schedules(status, priority);

-- 节假日日历（支持法定节假日与调休）
CREATE TABLE holiday_calendars (
    id BIGSERIAL PRIMARY KEY,
    code TEXT NOT NULL UNIQUE,
    name TEXT NOT NULL,
    timezone TEXT NOT NULL DEFAULT 'Asia/Shanghai',
    status TEXT NOT NULL DEFAULT 'active',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE holiday_dates (
    id BIGSERIAL PRIMARY KEY,
    calendar_id BIGINT NOT NULL REFERENCES holiday_calendars(id) ON DELETE CASCADE,
    date DATE NOT NULL,
    day_type TEXT NOT NULL DEFAULT 'holiday' CHECK (day_type IN ('holiday','working_day')),  -- working_day 用于调休上班
    name TEXT NOT NULL DEFAULT '',
    UNIQUE (calendar_id, date)
);

CREATE TABLE ratio_schedule_calendars (
    schedule_id BIGINT NOT NULL REFERENCES ratio_schedules(id) ON DELETE CASCADE,
    calendar_id BIGINT NOT NULL REFERENCES holiday_calendars(id) ON DELETE CASCADE,
    PRIMARY KEY (schedule_id, calendar_id)
);
```

命中解析规则（写入实现与测试）：

1. 取组织 `timezone`（无组织用全局规则时区）。
2. 候选规则 = `status='active' AND effective_at<=now() AND (expires_at IS NULL OR expires_at>now())` 且（org 规则匹配 org_id，或 global 规则）。
3. 先判节假日：若请求日命中某绑定日历的 `holiday` → 仅保留引用该日历的规则；命中 `working_day`（调休）→ 按工作日规则处理。
4. 按 `priority ASC` 取第一条匹配（周几 + 时段，支持跨午夜）。
5. 无任何匹配 → scene 回落 `chat`（默认）。

### 后端任务

- `internal/pricing/store.go`：
  - 新增 `ResolveScene(ctx, orgID int64, at time.Time) (scene string, scheduleID int64, err error)`。
  - `Ratios(...)` 增加带时间的变体 `RatiosAt(ctx, orgID, model, plan, seat, scene, at)`；保留旧签名兼容测试。
- `internal/gateway/relay.go`：
  - `calculate()` / 预扣路径中，调用 `ResolveScene`（用 `time.Now()` 或请求开始时间）得到真实 scene，替换硬编码 `"chat"`。
  - `pricing.Snapshot` 增加字段：`scene_schedule_id`、`scene`、`timezone`，保证账单可解释。
- 运营 API（挂 `registerOperationsRoutes`，权限沿用 `operations:price:*`）：
  - `GET/POST /ops/ratio-schedules`、`PATCH /ops/ratio-schedules/:id`、`POST /ops/ratio-schedules/:id/status`。
  - `GET/POST /ops/holiday-calendars`、`POST /ops/holiday-calendars/:id/dates`（批量导入）、`DELETE /ops/holiday-calendars/:id/dates/:date`。

### 前端任务

- 倍率管理页新增"峰谷时段"区块：
  - 规则列表：名称、范围（全局/组织）、scene、时区、周几、起止时间、优先级、状态。
  - 新建/编辑 Drawer；组织选择器复用现有客户数据。
  - 节假日日历管理：年份视图或列表 + 批量粘贴导入（`YYYY-MM-DD 名称` 每行一条）。

### 测试要点

- 时区：组织 `Asia/Shanghai` 09:30 请求命中 peak，UTC 同时刻不命中。
- 跨午夜：`22:00~06:00` 规则覆盖凌晨 02:00。
- 周末：周六 11:00 不命中工作日规则。
- 节假日优先：国庆假期 priority=10 的 holiday 规则覆盖普通工作日规则；调休 `working_day` 恢复工作日判定。
- 组织规则覆盖全局规则（priority 相同时 org 优先）。
- 账单快照包含 `scene_schedule_id`，发布/修改 schedule 不影响历史快照。

### 验收标准

- [ ] 配置"工作日 09:00-18:00 peak 1.2 / 其他时间 off_peak 0.8 / 周末 weekend 0.5"后，三个时段发起请求，扣费倍率正确。
- [ ] 组织 A 配置专属峰谷，组织 B 不受影响。
- [ ] 每条请求的 `ratio_snapshot` 能回答"这笔账按哪个场景、哪条规则计的"。
- [ ] 节假日导入后当天自动切换倍率，调休日恢复工作日倍率。
- [ ] 全量测试与迁移 up/down/up 通过。

### 涉及文件

`db/migrations/0016_ratio_schedules.up/down.sql`、`internal/pricing/store.go`、`internal/pricing/pricing_test.go`、`internal/gateway/relay.go`、`internal/governance/store.go`、`internal/app/api/handlers.go`、`web/src/ops/OpsRatios.tsx`（或 OpsFinance 扩展）、`web/src/ops/ops.css`。

### 风险与待确认

- 节假日数据来源（手工维护 vs 导入法定节假日 API）——首期手工+批量导入即可。
- 是否需要"次日预扣与实际扣减时刻不一致"（长请求跨过 18:00）——**决策：按请求进入时刻冻结倍率**，快照记录，不按结束时刻重算（与价格快照原则一致）。

### 完成记录

- **状态**：已完成（2026-12-07，M2 第 2 次实施）。
- **实现**：迁移 `0017_ratio_schedules`（ratio_schedules / holiday_calendars / holiday_dates / ratio_schedule_calendars 四表）；`pricing.ResolveScene` 引擎（组织时区、周几、时段、跨午夜、节假日、调休 working_day、org 覆盖 global、priority 排序）；`PriceStore` 接口扩展并在 relay 的 `calculate()` 与 `estimateCredits()` 接入（预扣与最终计费使用同一请求时刻）；账单快照新增 `scene` / `scene_timezone` / `scene_schedule_id`；运营 API 七个（ratio-schedules 列表/创建/编辑/启停 + holiday-calendars 列表/创建/日期批量导入/删除）；前端 OpsRatios 增加三个 tab（倍率版本 / 峰谷时段 / 节假日日历），含规则表单、周几多选、日历绑定、批量导入文本框。
- **验证证据**：
  - `TestResolveSceneWeekdayWindowAndWeekend` / `TestResolveSceneOvernightWindowAndTimezone` / `TestResolveSceneHolidayAndMakeupWorkingDay` / `TestResolveSceneOrganizationOverridesGlobal`（真实 PostgreSQL）：工作日窗口、周末回落、跨午夜 22:00–06:00、同一时刻 UTC/Shanghai 一致、节假日优先、调休恢复工作日、组织规则覆盖全局，全部通过。
  - HTTP 冒烟：创建 scene scope 倍率 1.2（审批→发布）→ 创建工作日峰谷规则 → 引擎解析 2027-06-16（周三）10:00 命中 `peak` 且 `Ratios()` 返回 1.2 倍率 → 周六回落 `chat`；冒烟数据已清理。
  - 迁移 `up → down → up` 通过；`make test`、`go vet ./...`、`npm run build`、`tsc --noEmit` 全部通过。

---

## 4. M3：套餐模型重构与运营管理

### 目标

把"商业由套餐决定"这条主线接通：套餐成为**组织级商业规则模板**（计费模式、额度、周期、限流、模型范围、席位模板、超额策略），合同签约套餐后运行时真正生效。

### 范围

- In Scope：套餐表结构升级、运营 CRUD+审批+版本化、合同绑定套餐、运行时 planSelector 真实化、模型范围与限流生效。
- Out of Scope：席位多周期额度的生成与展示（M4）、旧用户级订阅体系下线（M4 一并处理）。

### 数据库（迁移 0017）

采用"壳 + 版本"模式，保持可回滚：

```sql
-- plans 升级为组织级套餐壳（保留 id/code/name/status/overflow_policy）
ALTER TABLE plans
  ADD COLUMN billing_mode TEXT NOT NULL DEFAULT 'hybrid'
    CHECK (billing_mode IN ('balance','period','seat','hybrid')),
  ADD COLUMN description TEXT NOT NULL DEFAULT '',
  ADD COLUMN current_version_no BIGINT NOT NULL DEFAULT 1;

-- 套餐版本（每次修改生成新版本，发布后不可变）
CREATE TABLE plan_versions (
    id BIGSERIAL PRIMARY KEY,
    plan_id BIGINT NOT NULL REFERENCES plans(id) ON DELETE CASCADE,
    version_no BIGINT NOT NULL,
    billing_mode TEXT NOT NULL,
    period_type TEXT NOT NULL DEFAULT 'monthly',       -- monthly/quarterly/yearly/custom
    validity_days INTEGER,                              -- NULL=长期
    base_credits BIGINT NOT NULL DEFAULT 0,             -- 每周期额度（权益包模式）
    balance_credits BIGINT NOT NULL DEFAULT 0,          -- 初始余额（余额模式）
    overflow_policy TEXT NOT NULL DEFAULT 'reject',
    rate_limit_tps INTEGER NOT NULL DEFAULT 0,          -- 0=不限
    rate_limit_rpm INTEGER NOT NULL DEFAULT 0,
    rate_limit_tpm BIGINT NOT NULL DEFAULT 0,
    concurrency_limit INTEGER NOT NULL DEFAULT 0,
    status TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','approved','active','retired')),
    created_by BIGINT REFERENCES internal_users(id),
    approved_by BIGINT REFERENCES internal_users(id),
    reason TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (plan_id, version_no)
);

-- 套餐模型范围
CREATE TABLE plan_version_models (
    plan_version_id BIGINT NOT NULL REFERENCES plan_versions(id) ON DELETE CASCADE,
    model TEXT NOT NULL,                                -- 与 models.name 对齐；'*'=全部
    PRIMARY KEY (plan_version_id, model)
);

-- 席位类型模板（Coding Plan 公平使用在 M4 生效）
CREATE TABLE plan_version_seat_templates (
    plan_version_id BIGINT NOT NULL REFERENCES plan_versions(id) ON DELETE CASCADE,
    seat_type TEXT NOT NULL CHECK (seat_type IN ('api','coding_plan')),
    scene_ratio_selector TEXT NOT NULL DEFAULT 'default',
    five_hour_credits BIGINT NOT NULL DEFAULT 0,
    weekly_credits BIGINT NOT NULL DEFAULT 0,
    monthly_credits BIGINT NOT NULL DEFAULT 0,
    rate_limit_tps INTEGER NOT NULL DEFAULT 0,
    rate_limit_rpm INTEGER NOT NULL DEFAULT 0,
    rate_limit_tpm BIGINT NOT NULL DEFAULT 0,
    concurrency_limit INTEGER NOT NULL DEFAULT 0,
    overflow_policy TEXT NOT NULL DEFAULT 'reject',
    PRIMARY KEY (plan_version_id, seat_type)
);

-- 合同绑定套餐版本
ALTER TABLE contracts
  ADD COLUMN plan_id BIGINT REFERENCES plans(id),
  ADD COLUMN plan_version_id BIGINT REFERENCES plan_versions(id);
```

数据迁移：把现有 `plan_entitlements` 聚合为每个 plan 的 v1 版本；组织合同按 billing_mode 关联到同名语义的默认套餐（无则留 NULL，不强行造数）。

### 后端任务

1. **运营套餐 API**（`internal/governance/store.go` + `handlers.go`）：
   - `GET  /ops/plans`（升级现有只读接口：返回壳+当前版本摘要）
   - `POST /ops/plans` 创建壳 + v1 draft
   - `POST /ops/plans/:id/versions` 提交新版本
   - `POST /ops/plan-versions/:id/approve` 双人审批
   - `POST /ops/plan-versions/:id/publish` 生效（旧版本 retired，`plans.current_version_no` 更新）
   - `POST /ops/plans/:id/disable`
   - 审计：`resource_type='plan'/'plan_version'`。
2. **签约联动**：
   - `POST /ops/organizations/:id/contract` 创建/更新合同并绑定 `plan_version_id`；生效时按 billing_mode 生成/刷新 `quota_accounts`（balance→余额账，period→周期包）。
   - 合同事件 `package_issue/balance_issue` 增加可选 `plan_version_id`，事件处理优先用套餐模板生成额度。
3. **运行时真实化**：
   - `identity.AuthenticateGatewayKey` 的合同查询加入 `plan code`（`plans.code`），`GatewayContext` 增加 `PlanCode`。
   - `relay.go` 的 `planSelector` 从 `billingMode()` 改为 `gatewayCtx.PlanCode`（无套餐时回落 billing_mode，兼容存量合同）。
   - 模型范围校验：套餐 `plan_version_models` 与 API Key allowed_models 取交集。
   - 组织限流：合同绑定的套餐版本限流覆盖 `organizations` 表默认值（取两者较小值，空值不覆盖）。

### 前端任务

- 新增运营页面 `web/src/ops/OpsPlans.tsx`，菜单加"套餐管理"：
  - 套餐列表（壳）：编码、名称、计费模式、当前版本、状态。
  - 版本详情 Drawer：额度、周期、有效期、限流、模型范围、席位模板表格。
  - 版本操作：提交新版本、审批、发布、禁用，全程确认弹窗。
- `OpsOrganizations.tsx` 客户详情增加"签约套餐"操作（选套餐版本 + 生效时间）。

### 测试要点

- 版本不可变：发布后 v1 的额度/限流不可修改，只能发 v2。
- 套餐发布后新请求才生效，历史 `ratio_snapshot`/`billing_transactions` 不变。
- 组织签约 seat 套餐后 `planSelector` 命中 `ratio_versions.scope='plan'` 的倍率。
- 模型范围：套餐允许 gpt-4o、Key 允许 claude → 请求 claude 返回 `MODEL_NOT_ALLOWED`。
- 限流覆盖：套餐 TPM 50 万 < 组织 100 万 → 生效 50 万。

### 验收标准

- [ ] 运营后台可完成"创建套餐→配置版本→双人审批→发布→组织签约"全流程。
- [ ] 网关按签约套餐的模型范围与限流执行。
- [ ] 套餐 scope 倍率在真实请求中生效。
- [ ] 存量合同（无套餐绑定）行为不变（回落 billing_mode）。
- [ ] 全量测试与迁移 up/down/up 通过。

### 涉及文件

`db/migrations/0017_plan_versions.up/down.sql`、`internal/governance/store.go`、`internal/app/api/handlers.go`、`internal/identity/store.go`、`internal/identity/models.go`、`internal/gateway/relay.go`、`internal/gateway/contract_store.go`、`web/src/ops/OpsPlans.tsx`、`web/src/ops/OpsOrganizations.tsx`、`web/src/ops/OpsWorkspace.tsx`、`web/src/ops/ops.css`。

### 风险

- 旧 `user_subscriptions`/`plan_entitlements` 与新组织套餐并存易混淆——**本期内旧表只读不动**，M4 统一收口。
- 合同事件外部调用方（业务系统）需同步传 plan_version_id，需与外部确认字段名。

### 完成记录

- **状态**：已完成（2026-12-07，M3 第 3 次实施）。
- **实现**：迁移 `0018_plan_versions`（plans 升级组织级壳 + plan_versions / plan_version_models / plan_version_seat_templates + contracts 绑定套餐版本，存量套餐自动回填 v1 active）；governance 套餐版本生命周期（创建/自审批拒绝/他人审批/发布归档旧版/停用）与 `SignOrganizationPlan`（签约联动生成 balance/period quota_accounts）；七个运营 API（plans/plan-versions/审批/发布/停用/组织签约，全部审计）；运行时真实化——`AuthenticateGatewayKey` 携带 `PlanCode`/`PlanModels` 并用 `LEAST` 套餐限流覆盖组织默认值，relay `planSelector` 优先套餐编码，套餐模型范围在 prepare 阶段强制校验；前端新增 `OpsPlans.tsx` 套餐管理页（版本列表/提交新版本/审批/发布/停用）并挂菜单，客户管理页新增"签约套餐"操作。
- **验证证据**：
  - `TestPlanVersionLifecycleAndSignOrganization`（真实 PostgreSQL，count=2 连跑无残留）：v1 draft→自审批 409→他人审批→发布 active→v2 发布后 v1 retired→组织签约→quota_accounts 生成→合同 PlanCode 断言，全部通过。
  - `TestPlanSelectorPrefersSignedPlanCode`：planSelector 优先 PlanCode、无套餐回落 billing_mode。
  - HTTP 冒烟（18080）：创建套餐（模型范围+限流）→ 审批 → 发布 → 组织 1 签约 → 数据库验证合同绑定 m3-smoke-plan v1 且 quota_accounts 生成 3,000,000 credits；冒烟数据已清理并恢复原合同。
  - 迁移 `up → down → up` 通过；`make test`、`go vet ./...`、`npm run build` 全部通过。

---

## 5. M4：席位权益与 Coding Plan 落地

### 目标

打通席位订阅执行链路：席位额度、席位限流、Coding Plan 5 小时/每周/每月公平使用全部走统一 `quota_accounts`，消除旧 `seat_quotas` 双轨。

### 范围

- In Scope：seat_issue 生成席位额度账本、席位限流写入、多周期重置、客户控制台席位管理页、旧表桥接与废弃。
- Out of Scope：加油包购买流程（业务系统负责，网关只接收 booster 事件）。

### 后端任务

1. **seat_issue 增强**（`internal/gateway/contract_store.go`）：
   - payload 支持 `plan_id`（推荐）或直接 `seat_entitlements`（five_hour/weekly/monthly credits + limits）。
   - 创建/更新 seat 时同步写入 `seats.rate_limit_per_second/minute/tpm/concurrency`（从 `plan_version_seat_templates` 读取）。
   - 为每个周期生成 `quota_accounts(owner_type='seat', owner_id=seat_id, source_type='seat_quota', period_type, period_key, source_id='seat:{id}:{period}', total/remaining, priority=30)`。
2. **周期重置统一**（`internal/commercial/store.go`）：
   - `ResetPeriods` 改为重置 `quota_accounts` 中的 `period_package` 与 `seat_quota`（按 `reset_at` 滚动窗口生成新 period_key 记录），不再写旧 `entitlement_balances`/`seat_quotas`。
   - 5 小时窗口按"席位首次调用"滚动（PDF §5.3.4）：首次请求时若当前周期无记录则创建 `period_start=now, reset_at=now+5h`。
3. **鉴权与扣减**：
   - `AuthenticateGatewayKey` 已支持 seat limits，本步只需保证 seat_issue 写入后非 0。
   - `quota.LoadAccounts` 已支持 seat 账本，验证多账本优先级：席位 5h → 席位 weekly → 席位 monthly → 组织池（overflow_policy=organizational_pool 时）。
4. **客户控制台**：
   - 新页面或扩展 `Plans.tsx`：席位列表（类型、状态、绑定人、项目）、分配/换绑/禁用（组织 admin 权限）、本人席位用量。
   - Coding Plan 展示三窗口剩余额度与重置倒计时、超额策略提示、模型可用性。
5. **旧体系收口**：
   - `entitlement_balances`/`seat_quotas` 标记 deprecated：保留读兼容一个版本，Worker 不再写入；提供一次性数据迁移脚本把旧余额折算成 `quota_accounts`。

### 测试要点

- seat_issue 后：席位请求被席位 5h 账本扣减，5h 耗尽自动落 weekly，monthly 耗尽按 overflow_policy 拒绝或落组织池。
- 席位限流：SeatTPM 生效返回 429 且错误可解释。
- 三窗口并发控制：5h/weekly/monthly 同时不足时返回最具体错误（优先 5h）。
- 换绑用户后旧用户额度不带入新用户。
- 旧余额迁移脚本幂等（重跑不重复入账）。

### 验收标准

- [ ] `source_type='seat_quota'` 的 quota_accounts 有真实写入与扣减路径。
- [ ] Coding Plan 席位在控制台可见 5h/周/月剩余额度与重置时间。
- [ ] 席位级 TPS/TPM/并发可触发且生效。
- [ ] Worker 重置逻辑只操作新账本，旧表不再增长。
- [ ] 全量测试与迁移验证通过。

### 涉及文件

`db/migrations/0018_seat_quota_accounts.up/down.sql`、`internal/gateway/contract_store.go`、`internal/quota/store.go`、`internal/commercial/store.go`、`internal/app/worker/runner.go`、`web/src/pages/Plans.tsx`（或新增 Seats.tsx）、`web/src/pages/APIKeys.tsx`、`internal/app/api/handlers.go`。

### 风险

- 5 小时滚动窗口与"固定整点重置"语义差异需在产品上确认（PDF 建议滚动）。
- 旧数据迁移涉及资金字段，必须双人复核 + 幂等 + 回滚脚本。

---

## 6. M5：组织运营动作与限流配置

### 目标

补齐 PDF §9.1 运营动作：暂停/恢复、限流调整、IP 白名单/专线接入编辑、Key 级完整限流开放。

### 后端任务

- `PATCH /ops/organizations/:id`：`status`（active/suspended/terminated）、`risk_level`、组织级 `rate_limit_tps/rpm/tpm/concurrency`。
  - 暂停时联动写一条 `risk_controls(action='suspend')`，并使网关鉴权立即返回 `ORG_NOT_ACTIVE`（现有逻辑已判状态，只缺入口）。
- `PATCH /ops/organizations/:id/access`：编辑 `org_access_rules`（region/endpoint/allowed_cidrs/failover），校验 CIDR 格式。
- `createAPIKey` 请求体开放 `rate_limit_tpm / concurrency_limit / rate_limit_per_second`（DB 列已存在，`identity.CreateAPIKeyOptions` 补字段）。
- 全部写操作审计。

### 前端任务

- `OpsOrganizations.tsx` 详情页：
  - 状态操作（暂停/恢复，带确认+原因输入）。
  - 限流编辑表单（四项，保存后即时生效）。
  - 接入配置编辑（区域、白名单 CIDR 多行输入）。
- `web/src/pages/APIKeys.tsx`：创建 Key 表单增加 TPM/并发（高级折叠区）。

### 验收标准

- [ ] 暂停组织后该组织所有 Key 立即 403，恢复后可用。
- [ ] 修改组织 TPM 后网关下一分钟窗口生效。
- [ ] 白名单改窄后原 IP 403 `ACCESS_FORBIDDEN`。
- [ ] Key 级 TPM/并发可创建并在请求中生效。
- [ ] 审计可追溯全部操作。

---

## 7. M6：商业告警闭环

### 目标

补齐 PDF §8.2.6 告警场景：余额阈值、套餐到期、credits 包耗尽、席位额度耗尽，并支持组织级通知管理员。

### 后端任务

- `alert_rules` 增加 `scope_type`（user/org/seat）与 `org_id`；`metric` 新增枚举：
  - `balance_below`（组织/席位剩余额度阈值）
  - `plan_expiring`（合同/套餐 N 天内到期）
  - `package_exhausted`（period_package 剩余=0 且仍在有效期）
  - `seat_quota_exhausted`
- 修正现有 `credit_usage` 指标：改查 `usage_requests.final_micro_credits`，而非 `total_tokens`。
- `EvaluateAlerts`（Worker 周期）扫描 `quota_accounts`/`contracts`/`seats`，组织级告警通知所有 `org_users.role='admin'` 成员。
- 告警 API：运营端 `GET /ops/alerts`（跨组织），客户端沿用 `/governance/alerts`。

### 前端任务

- 客户告警页增加新指标类型表单与事件展示。
- 运营概览 `/ops/overview` 顶部增加"商业告警"卡片（余额/到期/耗尽计数，点击跳客户详情）。

### 验收标准

- [ ] 余额低于阈值触发告警并通知组织管理员。
- [ ] 套餐到期前 7 天触发一次性告警（不重复轰炸）。
- [ ] `credit_usage` 数值等于真实 credits 消耗。
- [ ] 全量测试通过。

---

## 8. M7：可靠性补齐（可穿插）

### 8.1 Outbox 接 Kafka

- `internal/app/worker/runner.go` 的 `MarkOutboxPublished` 前真正调用 Kafka producer（`github.com/segmentio/kafka-go` 或现有 MQ 依赖），topic 按方案 §10.6.2：`gateway.request.usage` / `gateway.request.failed` / `billing.consume`。
- 发布成功才标记 published；失败递增 attempts、退避、死信。
- 本地 docker-compose 已含 Kafka，增加集成测试：发布→消费→断言 topic 内容。
- 降级：Kafka 不可用时 outbox 保持 pending（现状即安全），不丢事件。

### 8.2 预扣安全系数

- `estimateTokens` 增加 profile：普通 ×1.1、长输出（max_tokens>4k）×1.2、新模型（无历史）×1.5、未知场景 ×2。
- 系数可按模型配置（`model_channels.cost_factor_micro` 已有雏形，或加到价格版本）。
- **只影响预扣冻结，不影响最终扣减**；actual>estimated 时允许按实际扣（现有 `allocateActual` 会报错，需放宽为"实际超出部分从下一优先级账本补扣或直接落组织余额"），并记录补偿。
- 回归：流式长输出不再因低估导致 `BILLING_ERROR`。

### 8.3 usage_report 回传

- `contract_sync_events` 的 `usage_report` 从 no-op 改为：按事件 payload 的回调地址或合同配置的 webhook，POST 用量汇总（幂等键=usage window）。
- 失败进入重试队列，告警接入 M6。

### 验收标准

- [ ] outbox 事件可在 Kafka topic 中消费到，Worker 重启不丢不重。
- [ ] 长输出请求预扣充足，结束时无计费失败。
- [ ] 业务系统可收到网关回传用量。

---

## 9. M8：配置快照发布与网关原子加载

### 目标

实现 PDF §10.4"控制面发布配置版本→网关拉取快照→原子切换→保留上一版本回滚"，替代每请求查库。

### 后端任务

- 快照内容：组织状态、合同/套餐、限流、模型白名单、价格版本、倍率版本、峰谷 schedule、全局保护参数。
- 发布流程：运营触发 → 组装 JSONB → 写 `runtime_config_snapshots`（checksum、version）→ 通知网关（轮询或 MQ `config.change`）。
- 网关侧：`Service` 增加配置快照缓存，`atomic.Value` 切换；查询类（价格/倍率/鉴权辅助）优先读快照，DB 只作冷启动加载。
- 回滚：切回上一 active 快照，只影响后续请求。
- 一致性兜底：快照未加载时回落 DB 直查（保证可用性），并打指标。

### 验收标准

- [ ] 发布新价格/倍率后网关 ≤5s 内切换（轮询间隔可配）。
- [ ] 回滚只影响后续请求，历史账单不变。
- [ ] DB 短暂不可用时网关仍可用最近快照服务。
- [ ] 快照 checksum 校验失败自动拒绝加载并告警。

---

## 10. 全局非功能要求

1. **计费红线**：额度不超卖、不少扣、不多扣；所有变更必须带幂等键与对账兜底（沿用现有机制）。
2. **账单可解释**：每次调用的 `price_snapshot`/`ratio_snapshot` 必须完整回答"用了什么价格、哪些倍率、哪个时段规则、哪条路由"。
3. **版本化不可变**：价格、倍率、套餐一经发布不可修改，只能发新版本；回滚是切换引用，不改历史。
4. **双人审批**：价格、倍率、套餐版本发布必须提交人≠审批人。
5. **兼容优先**：每期保持存量合同/存量请求行为不变；新能力未配置时回落旧逻辑。
6. **测试门禁**：`make test` + 迁移 up/down/up + 涉及计费的集成断言快照不变。

---

## 11. 建议实施节奏

- **第 1 次**：M1（倍率管理闭环）——见效最快，1.5 人日。
- **第 2 次**：M2（峰谷倍率引擎）——直接补上你问的"节假日/峰谷倍率"，2.5 人日。
- **第 3 次**：M3 前半（套餐表结构 + 运营 CRUD + 审批）。
- **第 4 次**：M3 后半（合同签约联动 + 运行时真实化 + 模型/限流生效）。
- **第 5 次**：M4（席位权益与 Coding Plan）。
- **第 6 次**：M5 + M6（运营动作 + 商业告警）。
- **第 7 次**：M7（可靠性，可与任意期穿插）。
- **第 8 次**：M8（配置快照，最后做，依赖前面配置面稳定）。

每完成一期，在本文档对应小节末尾追加"完成记录"（日期、提交 hash、验证证据），并同步更新 `roadmap/status.md`。

---

## 12. 待确认事项（实施前询问产品/业务）

1. 峰谷倍率的具体商务规则：工作日/周末/节假日时段边界与倍率数值（本文示例按 PDF）。
2. 节假日日历维护责任方与数据源（手工 / 法定节假日导入）。
3. 套餐与合同的对应关系：一份合同只能签一个套餐版本，还是可叠加多个权益包（建议：一个主套餐 + 多个叠加包）。
4. Coding Plan 5 小时窗口采用"滚动窗口"还是"固定整点"（PDF 建议滚动，实现按滚动设计）。
5. 业务系统合同事件是否会传 `plan_version_id`，字段命名需对齐。
6. 预扣低估时的策略：按实际扣减（推荐）还是按预估封顶。
