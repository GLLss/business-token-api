# Business Token API

大模型 Token 网关模块化单体工程。

## 本地启动

```bash
make dev
```

该命令会启动 PostgreSQL、Redis、Kafka、API、Worker 和前端开发服务器。

演示账号密码统一为 `Demo123!`：管理员 `admin@demo.test`，普通用户 `user@demo.test`。

## 验证

```bash
make test
make build
```

## 上游模型调用

默认使用 OpenAI-compatible 上游，可通过 `UPSTREAM_BASE_URL`、`UPSTREAM_API_KEY`、`UPSTREAM_TIMEOUT` 配置。
`/v1/chat/completions` 支持非流式和 SSE 流式调用；流式请求使用 Redis lease 防重复，并记录首 Token 延迟、部分成功和计费不确定状态。

## 限流配置

用户级基础并发限流默认 60 次/分钟，可通过 `RATE_LIMIT_PER_MINUTE` 配置；限流命中返回 HTTP 429 和 `rate_limit_exceeded`。

## 商业额度与 Key

套餐支持 5 小时/周/月周期权益、加油包、席位独立额度与账户余额，按“周期权益 → 加油包 → 席位额度 → 余额”扣减。API Key 支持标准/Coding Plan 分组、模型权限、按 Key 限流、有效期、轮换、禁用、删除和操作审计。

## 运营与治理

运营后台位于 `/console/ops/*`，覆盖客户与准入、商业与套餐、价格版本、模型与路由、配置发布、对账中心、风控与安全和运行观测。价格与配置发布必须由不同账号审批；对账冲正必须先审批；高危操作写入审计日志。

生产运维材料见 `docs/operations-runbook.md` 与 `docs/production-readiness.md`，压测脚本为 `scripts/load-test.mjs`。
