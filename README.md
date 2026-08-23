# task171-tracecut — 分布式追踪因果链截断诊断服务

基于 REQ-20260822-033 生成。平台可观测性工程师需要定位一次跨服务请求为何在
追踪系统中断链，并区分**真实服务故障**、**采样策略丢弃**与**上下文传播缺失**。
本服务登记服务采样策略与传播约定，写入 span 与消息关联，从根请求重建因果链，
标记缺失父 span、矛盾时间与策略预期外的采样断点；工程师确认诊断后形成可复现的
截断规则例外，后续相同链路可自动归类。

## 核心业务闭环

1. **登记策略**：按服务/操作模式登记采样策略（采样率 + 错误保留）。
2. **摄取 span**：流式写入 span 与消息传播关联；乱序到达按稳定序列合并，
   相同 span ID 内容不一致标记冲突，绝不静默覆盖。
3. **重建因果链**：从根重建父子关系与消息传播边；检测环、时间倒置；
   发现断点（孤儿 / 时间冲突 / 采样省略 / 传播缺失）。
4. **诊断分类**：断点生成候选诊断（含证据链：事实 / 期望 / 推断），
   工程师确认或驳回；确认后规则化为规则例外。
5. **自动归类**：后续相同断点特征命中规则 → 自动归类，无需重复人工诊断。
6. **封存与恢复**：封存批次冻结原始 span 哈希与当时策略，不可被新策略重新解释；
   重建游标持久化，重启后从未完成处继续。

## 实体与状态机

- **追踪批次**：接收中 → 可重建 / 证据不足 → 已诊断 → 已封存（终态）。
- **Span**：完整 / 孤儿 / 时间冲突 / 采样省略 / 传播缺失 / 冲突。
- **因果链**：构建中 / 连续 / 截断 / 存在环。
- **诊断**：候选 → 已确认 / 已驳回 → 规则化。

## 标准命令

```bash
export GO_BIN=$(which go)
CGO_ENABLED=0 GOTOOLCHAIN=local "$GO_BIN" build ./...
CGO_ENABLED=0 GOTOOLCHAIN=local "$GO_BIN" vet   ./...
CGO_ENABLED=0 GOTOOLCHAIN=local "$GO_BIN" test  ./...
"$GO_BIN" run ./cmd/tracecut --smoke-test
```

离线自检（--smoke-test）覆盖端到端场景：
1. 根 span 存在但消息消费者缺少传播上下文 → 传播缺失断点；
2. 策略应保留错误请求却缺失子 span → 采样违例诊断；
3. 乱序 span 在重启后收敛为同一链，冲突内容保留证据，封存批次拒绝追加。

## API 入口（统一 /api 前缀）

| 分组 | 方法与路径 | 说明 |
| --- | --- | --- |
| 策略 | POST /api/policies | 登记采样策略 |
| 策略 | GET /api/policies | 列出策略 |
| 策略 | GET /api/policies/{id} | 策略详情 |
| 策略 | PUT /api/policies/{id} | 更新策略 |
| 策略 | POST /api/policies/{id}/deactivate | 停用策略 |
| 批次 | POST /api/batches | 创建追踪批次 |
| 批次 | GET /api/batches | 批次列表（limit/offset） |
| 批次 | GET /api/batches/{id} | 批次详情 |
| 批次 | POST /api/batches/{id}/spans | 流式写入 span |
| 批次 | POST /api/batches/{id}/messages | 登记消息传播关联 |
| 批次 | POST /api/batches/{id}/rebuild | 重建 + 断点分类 |
| 批次 | POST /api/batches/{id}/seal | 封存批次 |
| 批次 | GET /api/batches/{id}/traces | trace 列表 |
| 批次 | GET /api/batches/{id}/breakpoints | 断点列表 |
| 批次 | GET /api/batches/{id}/diagnostics | 诊断列表（?status=） |
| 链路 | GET /api/traces/{traceID} | 按 traceID 查链路 |
| 链路 | GET /api/batches/{id}/traces/{traceID} | 批次内链路详情 |
| 诊断 | GET /api/diagnostics/{id} | 诊断详情（含证据） |
| 诊断 | POST /api/diagnostics/{id}/confirm | 确认诊断 |
| 诊断 | POST /api/diagnostics/{id}/reject | 驳回诊断 |
| 诊断 | POST /api/diagnostics/{id}/rulify | 规则化诊断 |
| 规则 | POST /api/rules | 登记规则例外 |
| 规则 | GET /api/rules | 规则列表（?kind=） |
| 规则 | GET /api/rules/{id} | 规则详情 |
| 规则 | DELETE /api/rules/{id} | 删除规则 |
| 规则 | POST /api/rules/{id}/toggle | 启停规则 |
| 规则 | POST /api/rules/match | 规则匹配测试 |
| 恢复 | GET /api/recovery/status | 恢复状态扫描 |
| 恢复 | POST /api/recovery/resume | 恢复未完成批次 |
| 统计 | GET /api/stats | 全局统计 |
| 健康 | GET /api/health | 健康检查 |
| 风险 | GET /api/batches/{id}/risk | 基于断点与诊断证据生成风险评分 |

请求头 `X-Tenant-ID` 指定租户（默认 `default-tenant`）。

## 启动

```bash
go run ./cmd/tracecut --addr :8080 --db task171-tracecut.db
```

## 持久化

SQLite（modernc.org/sqlite，纯 Go 无 CGO）。保存服务策略、span、传播边、
重建游标、断点、诊断证据与规则例外；封存快照保留原始 span 哈希与当时策略。
