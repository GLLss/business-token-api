# Feature 14 生产准入清单

- [x] API 与 Worker 提供进程、版本、依赖健康检查。
- [x] W3C `traceparent` 贯穿入口、上游调用、请求日志与控制台 Trace。
- [x] 运行观测页覆盖 QPS、成功率、P95、首 Token P95、限流、计费待处理和 MQ lag。
- [x] 关键依赖、计费异常、渠道异常、Worker 停止接入既有告警规则。
- [x] 配置版本、发布状态和回滚操作可审计。
- [x] 压测脚本支持非流式与流式并发验证。
- [ ] 云环境容量目标由业务最终确认后执行正式压测。
- [ ] PostgreSQL HA、Redis Cluster、Kafka 多副本由云平台资源验收。
- [ ] 每季度恢复演练和值班升级路径由运营负责人签署。

## 容量验证

```bash
LOAD_TEST_BASE_URL=http://127.0.0.1:8080 \
LOAD_TEST_API_KEY=... \
LOAD_TEST_CONCURRENCY=1000 \
LOAD_TEST_DURATION_MS=600000 \
node scripts/load-test.mjs
```

准入目标：网关开销 P95 < 30ms，首 Token 额外开销 P95 < 50ms，1000 并发流式无泄漏，Worker 峰值后 lag 5 分钟内恢复。
