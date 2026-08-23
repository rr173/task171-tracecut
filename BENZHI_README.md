# BENZHI 评测说明 — task171-tracecut

分布式追踪因果链截断诊断服务。定位跨服务请求断链原因，区分服务故障 / 采样丢弃 /
上下文传播缺失；重建因果链、标记断点、确认诊断并沉淀规则例外。

## 构建与验证命令

```bash
export GO_BIN=$(which go)
# 1) 编译
CGO_ENABLED=0 GOTOOLCHAIN=local "$GO_BIN" build ./...
# 2) 静态检查
CGO_ENABLED=0 GOTOOLCHAIN=local "$GO_BIN" vet   ./...
# 3) 单元测试
CGO_ENABLED=0 GOTOOLCHAIN=local "$GO_BIN" test  ./...
# 4) 离线自检（Docker 双架构验证的唯一判据）
"$GO_BIN" run ./cmd/tracecut --smoke-test
```

## 双架构 Docker 验证

```bash
# amd64
bash build_benzhi_docker.sh my-project linux/amd64
docker run --rm --platform linux/amd64 my-project --smoke-test

# arm64
bash build_benzhi_docker.sh my-project linux/arm64
docker run --rm --platform linux/amd64 my-project --smoke-test
```

`--smoke-test` 以 0 退出码结束即视为通过。

## --smoke-test 契约

不启动长驻服务；真实创建策略与批次、写入乱序 span 与消息关联、重建因果链、
验证四类断点（孤儿 / 采样违例 / 传播缺失 / 时间冲突）、确认诊断并规则化、
封存批次、关闭并重开数据库验证持久化与重启恢复、校验封存批次拒绝追加，
最后以 0 退出码结束；任何断言失败以非零退出码结束。

## API 摘要（统一 /api 前缀，请求头 X-Tenant-ID 指定租户）

- 策略：POST/GET /api/policies；GET/PUT /api/policies/{id}；POST /api/policies/{id}/deactivate
- 批次：POST/GET /api/batches；GET /api/batches/{id}
- 摄取：POST /api/batches/{id}/spans；POST /api/batches/{id}/messages
- 重建：POST /api/batches/{id}/rebuild；POST /api/batches/{id}/seal
- 查询：GET /api/batches/{id}/traces；GET /api/batches/{id}/breakpoints；
  GET /api/batches/{id}/diagnostics；GET /api/traces/{traceID}；
  GET /api/batches/{id}/traces/{traceID}
- 诊断：GET /api/diagnostics/{id}；POST /api/diagnostics/{id}/confirm|reject|rulify
- 规则：POST/GET /api/rules；GET/DELETE /api/rules/{id}；POST /api/rules/{id}/toggle；
  POST /api/rules/match
- 恢复/统计：GET /api/recovery/status；POST /api/recovery/resume；
  GET /api/stats；GET /api/health
- 风险：GET /api/batches/{id}/risk，返回按拓扑、时序、采样、传输和证据维度聚合的评分、指纹与建议。

## 组件版本

- Go 1.26.3（GOTOOLCHAIN=local，CGO_ENABLED=0）
- SQLite 3.46.1（modernc.org/sqlite v1.52.0，纯 Go 驱动）
