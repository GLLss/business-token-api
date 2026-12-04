# 阶段验收问题记录

## 请求明细接口返回 500，页面无法展示日志

- 严重级别：P1
- 复现步骤：
  1. 使用 `admin@demo.test` 登录 `http://127.0.0.1:5173`。
  2. 打开 `/console/request-logs`。
  3. 页面显示 `load request logs failed`；直接请求 `GET /api/request-logs` 返回 HTTP 500。
- 期望结果：请求明细列表正常展示，可筛选并进入详情。
- 实际结果：接口返回 `500 Internal Server Error`，页面只显示空列表和错误提示。
- 根因分析：`request_logs.error` 允许为 NULL，但 `identity.RequestLog.Error` 为 `string`，`ListRequestLogs`/`GetRequestLog` 直接扫描会导致类型转换失败。
- 涉及文件/接口：
  - `internal/identity/models.go`
  - `internal/identity/store.go`
- `internal/app/api/handlers.go`
- `GET /api/request-logs`

状态：已修复，NULL 兼容扫描完成，接口实测 HTTP 200。

## 团队/我的用量报表接口返回 500

- 严重级别：P1
- 复现步骤：
  1. 使用 `admin@demo.test` 登录。
  2. 打开 `/console/overview`。
  3. 页面显示 `load usage report failed`；直接请求 `GET /api/usage/report?scope=team&range=7d` 返回 HTTP 500。
- 期望结果：额度摘要、热力图、趋势、成员排行正常渲染。
- 实际结果：接口返回 500，页面所有指标回退为 0，热力图/趋势/排行为空。
- 根因分析：`internal/usage/store.go` 的活跃用户峰值 SQL 使用 `date_trunc(...) day` 作为列别名，PostgreSQL 解析失败；需要 `AS day` 或其他安全别名。
- 涉及文件/接口：
- `internal/usage/store.go`
- `GET /api/usage/report`

状态：已修复，SQL 别名已改为 `AS day`。

## 本地非流式调用缺少上游凭据，成功主链路无法验收

- 严重级别：P2
- 复现步骤：
  1. 创建 API Key 后请求 `POST /v1/chat/completions`。
  2. 网关认证通过，但上游返回 HTTP 401。
  3. 请求日志记录为 `error`，无法产生成功 usage 和账务联动。
- 期望结果：配置可用上游后，非流式调用成功、返回 usage，并在明细/用量/财务中一致展示。
- 实际结果：上游返回 `You didn't provide an API key`，成功链路被阻断。
- 根因分析：本地 dev 环境未提供有效 `UPSTREAM_API_KEY`。
- 涉及文件/接口：
  - `README.md`
- `internal/relay/service.go`
- `POST /v1/chat/completions`

状态：文档已说明需配置有效 `UPSTREAM_API_KEY`；网关保留显式上游错误与请求日志状态。

## 无权限角色仍能看到敏感页面操作表单

- 严重级别：P3
- 复现步骤：
  1. 使用 `seat@demo.test` 登录。
  2. 直接访问 `/console/api-keys` 或 `/console/finance`。
  3. 页面主体仍渲染创建 API Key 表单或财务指标卡片，并显示 `permission denied`。
- 期望结果：无权限页面呈现统一 403/无权限空态，不渲染可操作表单或误导性业务数据。
- 实际结果：后端返回 403，但页面仍保留完整业务布局和操作入口。
- 涉及文件/接口：
- `web/src/pages/APIKeys.tsx`
- `web/src/pages/Finance.tsx`
- `web/src/auth/AuthContext.tsx`

状态：已修复，403 时渲染统一无权限空态，不展示操作表单和业务数据。
