# Business Token API

大模型 Token 网关模块化单体工程。

## 本地启动

```bash
make dev
```

该命令会启动 PostgreSQL、Redis、Kafka、API、Worker 和前端开发服务器。

演示账号密码统一为 `Demo123!`。内部运营人员存储在 `internal_users`，外部客户/个人用户存储在 `users`，两类账号使用独立会话表：

| 身份 | 账号 | 入口 |
|---|---|---|
| 超级管理员 | `super@demo.test` | `/admin/login` |
| 管理员 | `ops@demo.test` | `/admin/login` |
| 财务运营 | `finance-ops@demo.test` | `/admin/login` |
| B端客户管理员 | `yf@demo.test` | `/login` |
| B端客户成员 | `shulan@demo.test` | `/login` |
| 个人用户 | `user@demo.test` | `/login` |

## 验证

```bash
make test
make build
```

## 上游模型调用

默认使用 OpenAI-compatible 上游，可通过 `UPSTREAM_BASE_URL`、`UPSTREAM_API_KEY`、`UPSTREAM_TIMEOUT` 配置。
模型支持 OpenAI 兼容和 Anthropic 原生协议，不做协议转换；渠道密钥使用 `CHANNEL_ENCRYPTION_KEY`（AES-256-GCM）加密存储，生产环境必须显式配置。
`/v1/chat/completions` 支持非流式和 SSE 流式调用；流式请求使用 Redis lease 防重复，并记录首 Token 延迟、部分成功和计费不确定状态。

## 限流配置

用户级基础并发限流默认 60 次/分钟，可通过 `RATE_LIMIT_PER_MINUTE` 配置；限流命中返回 HTTP 429 和 `rate_limit_exceeded`。

## 商业额度与 Key

套餐支持 5 小时/周/月周期权益、加油包、席位独立额度与账户余额，按“周期权益 → 加油包 → 席位额度 → 余额”扣减。API Key 支持标准/Coding Plan 分组、模型权限、按 Key 限流、有效期、轮换、禁用、删除和操作审计。

## 运营与治理

内部运营平台位于 `/ops/*`，覆盖运营概览、客户管理、用户管理、模型管理、审计日志和财务与对账。价格与配置发布必须由不同账号审批；对账冲正必须先审批；高危操作写入审计日志。

生产运维材料见 `docs/operations-runbook.md` 与 `docs/production-readiness.md`，压测脚本为 `scripts/load-test.mjs`。

## 专线网关整改基线（2026-12-05）

工程已接入第一版专线网关核心链路：

- `users` 只存储外部真实用户；`internal_users` 只存储平台内部运营人员，并拥有独立 `internal_sessions`。
- `organizations` 表示B端客户（某某公司），`org_users` 表示真实用户在该客户下的成员关系，可为 `admin` 或 `member`。
- `org_access_rules` 保存专线接入区域与 CIDR 准入；合同、额度、限流和白名单挂在客户维度。
- API Key 永远属于 `users`；`org_id` 为空表示个人 Key，不为空表示该用户在某个B端客户下的组织 Key，并通过 `(user_id, org_id)` 外键强制成员关系。
- 组织 Key 走组织额度、组织限流、合同与专线白名单；个人 Key 走用户额度与用户限流，并支持 Key 级 RPM/TPM/并发限制。
- PostgreSQL 为最终事实的 `quota_accounts`，Redis Lua 原子冻结/释放/扣减。
- `micro_credit` 整数计费，按输入、输出、缓存、工具 Token 与价格/倍率版本计算。
- `usage_requests`、`billing_transactions`、`outbox_events`、路由/价格/倍率快照。
- `GET /v1/models`、稳定网关错误码、限流响应头和 `Idempotency-Key` 语义。
- 合同事件同步接口、用量报表与对账查询接口。
- Worker 会处理遗留 Outbox、发布网关 Outbox、释放过期冻结、执行周期重置与对账。

配置 `INTERNAL_EVENTS_TOKEN` 后，`/internal/contract-events` 等内部接口要求 `X-Internal-Token`；本地默认仅允许 loopback 调用。生产部署必须显式配置 Kafka 发布器并验证 `acks=all`，当前仓库实现优先保证 DB Outbox/WAL 兜底链路。
