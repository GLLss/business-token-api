# 三种计费模式产品与技术方案

> 依据：2026-12-07 产品重新梳理。系统对外提供三种计费模式：API 模式、Coding Plan、Token Plan。
> 基线：Phase 2 M3 已交付套餐壳 + 版本化 + 合同签约 + 运行时真实化；本文在其上重构产品级模式，并吸收 M4 席位权益目标。

---

## 1. 三种计费模式定义

| 模式 | 英文编码 | 付费方式 | 额度载体 | 对标参考 |
|---|---|---|---|---|
| API 模式 | `api` | 预充值（元），按调用量后扣 | 现金余额账本（`balance`） | OpenAI API / 阿里云按量付费 |
| Coding Plan | `coding_plan` | 订阅费（元/期），含 credits 权益 | 席位周期账本（`seat_quota`，5小时/周/月三窗口） | 智谱 GLM Coding Plan（Lite/Pro/Max） |
| Token Plan | `token_plan` | 订阅费（元/席位/期），credits 按席位发放 | 席位周期账本（`seat_quota`，自然月） | 阿里云百炼 Token 套餐席位设计 |

### 1.1 API 模式（按量付费）

- 客户先充值（元），充值入组织现金余额账本。
- 每次调用按模型单价 `xx 元 / 百万 Token` 计费：输入、输出、缓存、工具四类 Token 分别计价后求和，再乘倍率。
- 余额不足即拒绝（`CREDITS_INSUFFICIENT`），不透支。
- 无订阅权益、无席位额度；限流走组织 + Key 默认值。

### 1.2 Coding Plan（订阅 + credits 公平使用）

- 多级别套餐（基础版 / 标准版 / 高级版 / 旗舰版），级别差异体现为：
  - 每 5 小时窗口 credits（公平使用，参考智谱“每 5 小时提示次数”）
  - 每周 / 每月 credits 上限
  - 模型范围（高级别解锁更强模型）
  - 席位限流（TPS / RPM / TPM / 并发）
- 席位授权后自动生成三窗口席位账本：5 小时 → 周 → 月依次扣减；耗尽后按超额策略处理（拒绝 / 加油包 / 组织池）。
- B 端按席位分配给成员，C 端等价单人席位。

### 1.3 Token Plan（订阅 + 席位 credits）

- 多级别席位套餐（基础 / 高级等），组织按席位数采购。
- 每席位每周期（默认自然月）发放固定 credits；额度归属席位，换绑不随人转移。
- 未用完额度默认月底清零（滚动策略可配置）；支持组织公共池溢出。
- 席位限流与模型范围随级别递增。

## 2. 双轨计费内核（Billing v3 重构）

> 2026-12-07 修正：Credits 与模型定价解耦，废除"1元=10万credits"固定汇率。

三种模式共用一套账本引擎（`quota_accounts`），但单位分轨：

- **元轨（API 模式）**：充值入 CNY 余额（micro-yuan 存储）；请求成本 = Σ(tokens × 元价格/百万tokens)，整数 ceil。
- **Credits 轨（Coding/Token Plan）**：订阅获得 Credits 权益（micro-credit 存储）；请求成本 = (输入×Input系数 + 缓存命中×Cached系数 + 输出×Output系数) / 10000。
- 每请求的计费单位由 API Key 所属套餐模式决定（api→元，coding_plan/token_plan→Credits），不跨单位混扣。
- 每请求**双成本均落库**（`cost_cny_micro` + `cost_credits_micro`），财务可用统一元口径对账。
- Credits 与元无固定兑换率：各模型"元/Credits 隐含比价"由其定价与系数决定。
- MCP 工具计费：调用次数 × 系数（Credits 轨）或 次×单价（元轨），系数配置在 `mcp_tools`。
- 账本：预扣冻结 → 实际结算 → 周期重置，幂等链路沿用。

## 3. 数据模型变更（迁移 0019）

```sql
-- 计费模式扩为产品级三模式 + 存量机制值兼容
plans.billing_mode / plan_versions.billing_mode / contracts.billing_mode
  IN ('api','coding_plan','token_plan','balance','period','seat','hybrid')

-- 级别（基础/标准/高级/旗舰）
plans.tier / plan_versions.tier IN ('basic','standard','advanced','flagship')

-- 订阅价格（元，微元存储 1e-6 元）
plan_versions.price_cny_micro BIGINT

-- 席位类型扩展
plan_version_seat_templates.seat_type IN ('api','coding_plan','token_plan')
```

### 模式 → 账本映射

| 模式 | 签约时生成 | 席位授权时生成 | 充值事件 |
|---|---|---|---|
| `api` | 无（可选赠送余额账本） | 无 | `balance_issue` → 组织余额账本 |
| `coding_plan` | 组织周期包（可选 base_credits） | coding_plan 席位 → 5h/周/月 `seat_quota` 账本 | 可选加油包 |
| `token_plan` | 无 | token_plan 席位 → 月度 `seat_quota` 账本 | 可选组织池充值 |

### 席位授权（seat_issue）增强

席位事件携带 `seat_type` 与 `plan_id` 时：

1. 按套餐当前 active 版本的 `plan_version_seat_templates` 写席位限流（TPS/RPM/TPM/并发）。
2. 为每个 credits>0 的周期生成 `quota_accounts(owner_type='seat', source_type='seat_quota')`：
   - `five_hour`：`reset_at = now + 5h`（首次授权滚动窗口）
   - `weekly`：下周一 00:00 重置
   - `monthly`：下自然月 1 日 00:00 重置
   - `source_id = 'seat:{id}:{period}'`，`priority = 30`
3. upsert 幂等（唯一键含 period_key），重复授权不重复入账。

## 4. 运行时链路

```text
请求 → 认证 Key → 合同/套餐解析
  ├─ PlanCode → plan scope 倍率（已有）
  ├─ PlanModels → 模型白名单（已有）
  ├─ 套餐限流 LEAST 覆盖组织默认（已有）
  └─ 账本扣减顺序（quota_accounts.priority 升序，数值越小越先扣）

| priority | source_type | 说明 |
|---|---|---|
| 10 | seat_quota / five_hour | Coding Plan 5小时窗口 |
| 20 | seat_quota / weekly | Coding Plan 周窗口 |
| 30 | seat_quota / monthly | Coding Plan / Token Plan 月度席位额度 |
| 40 | period_package | 组织周期包 |
| 45 | booster | 加油包（预留） |
| 50 | balance | 组织/用户现金余额（API 模式唯一来源） |

实际顺序：
```
api:         [balance]
coding_plan: [seat:5h] → [seat:weekly] → [seat:monthly] → [org包] → [余额]
token_plan:  [seat:monthly] → [org包] → [余额]
```
> 迁移 0019 同时把存量 balance(10→50)、period_package(20→40) 修正到该顺序，
> 使引擎行为与 README 记载的“周期权益 → 加油包 → 席位 → 余额”语义一致。

- `billingMode()` 已优先返回 `PlanCode`，三模式的 plan code 天然参与 plan-scope 倍率。
- API 模式余额不足返回 `402 CREDITS_INSUFFICIENT`（现状一致）。
- Coding Plan / Token Plan 席位额度耗尽按 `overflow_policy`：
  - `reject`：402
  - `booster`：落加油包账本（事件下发）
  - `organizational_pool`：落组织池/余额

## 5. 兼容与迁移策略

1. 存量 `balance/period/seat/hybrid` 套餐与合同行为完全不变（check 约束仅扩枚举）。
2. 新建套餐一律使用 `api/coding_plan/token_plan`；旧值仅作过渡兼容，运营端不再展示为可选项（新建表单）。
3. 种子数据补齐三模式演示套餐：`api-paygo`、`coding-basic`、`coding-pro`、`token-basic`、`token-pro`。
4. 旧 `entitlement_balances` / `seat_quotas` 双轨问题仍按 M4 计划收口（本期 seat_issue 已写新账本）。

## 6. 交付边界

本期交付：
- 迁移 + 三模式 schema；
- 套餐管理 API / UI 支持三模式、级别、订阅价；
- seat_issue 席位权益落地（限流 + 多周期账本）；
- 模型价格按 元/百万Token 展示；
- 集成测试覆盖三模式签约与席位授权。

后续（沿 M4/M5 计划）：
- 5 小时窗口“首次调用滚动”精细化（当前为授权时窗口）；
- 周期重置 Worker 统一切到 quota_accounts；
- 客户控制台席位自助管理页；
- 加油包购买流程与到期提醒。

## 7. 实施记录

- **状态**：已完成（2026-12-07）。
- **实现**：
  - 迁移 `0019_billing_modes`：三模式枚举（api/coding_plan/token_plan）、级别（basic/standard/advanced/flagship）、订阅价 `price_cny_micro`、token_plan 席位类型、账本优先级修正（balance 10→50、period 20→40）、三模式演示套餐种子。
  - `internal/pricing/currency.go`：平台汇率 1 元 = 100,000 credits 与 元/百万Token 换算。
  - governance 套餐模型与 API：三模式 + 级别 + 订阅价，模式化校验（api 禁周期额度、coding_plan 需席位窗口、token_plan 需席位月额度）；`SignOrganizationPlan` 按模式生成账本。
  - `seat_issue` 席位授权落地：写席位限流 + 生成 5h/周/月 `seat_quota` 账本（优先级 10/20/30，upsert 幂等）。
  - 运营端 `OpsPlans.tsx` 三模式表单与目录；客户端模型价格按 元/百万Token 展示。
- **验证**：
  - 集成测试 `TestSeatIssueProvisionsCodingPlanSeatEntitlements`、`TestTokenPlanSeatIssueCreatesMonthlySeatQuota`（真实 PostgreSQL）。
  - 迁移 up → down → up 通过；`go test ./...`、`go vet ./...`、`npm run build`、前端测试全部通过。
  - HTTP 冒烟：`/api/ops/plans` 返回 7 个套餐（含三模式 5 个种子），coding-pro 版本含 tier/价格/席位模板；模型价格返回 claude ¥21/M、gpt-4o ¥25/M 等元/百万Token 口径。


## 8. Billing v3 实施记录（2026-12-07）

- **迁移 0020**：`model_price_versions` 重构为 元价格（micro-yuan/百万tokens）+ 抵扣系数（coeff×1e6，每万tokens）；新增 `mcp_tools`；`quota_accounts.unit`（cny/credit）与约束；`usage_requests`/`billing_transactions`/`request_logs` 增加 `billing_unit` + 双成本列；删除 `model_prices`、`balances`、`plan_entitlements`、`user_subscriptions`、`entitlement_balances`、`booster_packs`、旧 `seat_quotas`、`plans.price_credits`。
- **引擎**：`pricing.CalculateCNY` / `pricing.CalculateCredits` 双轨；`billingUnit()` 按 Key 套餐模式选择扣费账本；MCP 工具用量从上游 usage 的 `mcp_tools`（数组或 map 形式）解析计费。
- **种子**：按产品截图配置 GLM-5.4（系数 4.6/1.1/16）、GLM-5.3（6.9/1.7/24）、GLM-5.3-Flash（1.15/0.28/4）与 MiniMax-M4（¥5/¥20/¥0.3）、MiniMax-M3.1-Flash（¥1/¥4/¥0.1）等 11 个模型；MCP 工具（联网搜索/网页读取/开源仓库，1.2/次）。
- **RPM 结论**：作为套餐"服务权益"保留在套餐配置（与 Credits 额度正交，随级别递增），不折算 Credits。
- **验证**：双轨成本断言测试（API 模式扣元、Plan 模式扣 Credits、MCP 工具计入两种成本）；迁移 down→up 实测；全量 go/web 测试通过；HTTP 冒烟确认 元/百万tokens 价格与系数展示正确。
