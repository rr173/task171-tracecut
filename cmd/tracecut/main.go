// Command tracecut 是分布式追踪因果链截断诊断服务入口。
// 支持 --addr（HTTP 监听地址）、--db（SQLite 数据库路径）与 --smoke-test
// （离线自检：真实写入 → 重建 → 诊断 → 规则化 → 重启恢复验证）。
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"task171-tracecut/internal/httpapi"
	"task171-tracecut/internal/model"
	"task171-tracecut/internal/service"
	"task171-tracecut/internal/store"
)

func main() {
	var (
		addr      = flag.String("addr", ":8080", "HTTP listen address")
		dbPath    = flag.String("db", "task171-tracecut.db", "SQLite database path")
		smokeTest = flag.Bool("smoke-test", false, "run offline smoke test and exit")
		tenant    = flag.String("tenant", "obs-platform", "default tenant id")
	)
	flag.Parse()

	if *smokeTest {
		if err := runSmokeTest(*dbPath, *tenant); err != nil {
			log.Fatalf("smoke test failed: %v", err)
		}
		fmt.Println("smoke test PASSED")
		return
	}

	st, err := store.Open(*dbPath)
	if err != nil {
		log.Fatalf("open store: %v", err)
	}
	defer st.Close()

	svc := service.New(st)
	srv := &http.Server{
		Addr:              *addr,
		Handler:           httpapi.NewServer(svc).Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	log.Printf("task171-tracecut listening on %s (db=%s)", *addr, *dbPath)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("serve: %v", err)
	}
}

// runSmokeTest 执行端到端离线自检并返回错误（任何失败都以非零退出码结束）。
// 覆盖需求端到端场景：
//  1. 根 span 存在但消息消费者缺少传播上下文 → 传播缺失断点；
//  2. 策略应保留错误请求却缺失子 span → 采样违例诊断；
//  3. 乱序 span 在重启后收敛为同一链，冲突内容保留证据。
func runSmokeTest(dbPath, tenant string) error {
	ctx := context.Background()
	if err := os.Remove(dbPath); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("clean db: %w", err)
	}

	st, err := store.Open(dbPath)
	if err != nil {
		return fmt.Errorf("open store: %w", err)
	}
	svc := service.New(st)

	// 1) 登记策略：错误请求必须保留。
	pol, err := svc.Policy.Create(ctx, tenant, model.SamplingPolicy{
		Name: "keep-errors", ServicePattern: "payment-*", OperationPattern: "*",
		SampleRate: 100, KeepError: true, Priority: 10,
	})
	if err != nil {
		return fmt.Errorf("create policy: %w", err)
	}
	if _, err := svc.Policy.Create(ctx, tenant, model.SamplingPolicy{
		Name: "sample-checkout", ServicePattern: "checkout-*", OperationPattern: "*",
		SampleRate: 50, KeepError: false, Priority: 5,
	}); err != nil {
		return fmt.Errorf("create policy: %w", err)
	}
	fmt.Printf("policy created: %s\n", pol.ID)

	// 2) 创建批次。
	batch, err := svc.CreateBatch(ctx, tenant, "smoke-trace-batch", "端到端自检批次")
	if err != nil {
		return fmt.Errorf("create batch: %w", err)
	}
	fmt.Printf("batch created: %s status=%s\n", batch.ID, batch.Status)

	// 3) 写入乱序 span（故意乱序：子先于父到达）+ 冲突内容 + 传播缺失场景。
	//    trace_alpha：错误请求声明子 span 缺失 → 采样违例；孤儿 span → 孤儿断点；
	//                  pay-charge 重复写入不同内容 → 冲突。
	//    trace_beta ：消费者缺少传播上下文 → 传播缺失。
	//    trace_gamma：子早于父开始 → 时间冲突。
	traceA := "trace_alpha"
	traceB := "trace_beta"
	traceC := "trace_gamma"
	spans := []*model.SpanInput{
		{TraceID: traceA, SpanID: "pay-root", Service: "gateway-svc", Operation: "dispatch",
			StartUs: 1000, EndUs: 1800, StatusCode: "ok",
			Attributes: []model.KVPair{{Key: "declared_children", Value: "pay-child"}}},
		{TraceID: traceA, SpanID: "pay-charge", ParentSpanID: "pay-root", Service: "payment-svc",
			Operation: "charge", StartUs: 1800, EndUs: 2600, StatusCode: "error"},
		{TraceID: traceA, SpanID: "orphan-span", ParentSpanID: "missing-parent", Service: "payment-svc",
			Operation: "orphan.op", StartUs: 2000, EndUs: 2500, StatusCode: "ok"},
		// 冲突内容：pay-charge 的重复写入（不同时间）→ 应标记冲突。
		{TraceID: traceA, SpanID: "pay-charge", ParentSpanID: "pay-root", Service: "payment-svc",
			Operation: "charge", StartUs: 1810, EndUs: 2610, StatusCode: "error"},
		// trace_beta：根存在但消费者无传播上下文。
		{TraceID: traceB, SpanID: "order-root", Service: "order-svc", Operation: "create",
			StartUs: 3000, EndUs: 4000, StatusCode: "ok"},
		{TraceID: traceB, SpanID: "inv-consumer", Service: "inventory-svc", Operation: "consume",
			StartUs: 4500, EndUs: 5000, StatusCode: "ok"},
		// trace_gamma：时间冲突（子早于父开始）。
		{TraceID: traceC, SpanID: "svc-root", Service: "gateway-svc", Operation: "dispatch",
			StartUs: 7000, EndUs: 8000, StatusCode: "ok"},
		{TraceID: traceC, SpanID: "svc-child", ParentSpanID: "svc-root", Service: "auth-svc",
			Operation: "verify", StartUs: 6500, EndUs: 7200, StatusCode: "ok"},
	}
	res, err := svc.IngestSpans(ctx, tenant, batch.ID, spans)
	if err != nil {
		return fmt.Errorf("ingest spans: %w", err)
	}
	if res.Conflicts < 1 {
		return fmt.Errorf("expected at least 1 conflict from duplicate span content, got %d", res.Conflicts)
	}
	fmt.Printf("ingested: inserted=%d conflicts=%d\n", res.Inserted, res.Conflicts)

	// 4) 登记消息传播关联（trace_beta 的消费者缺少上下文）。
	if err := svc.RegisterMessageLink(ctx, tenant, batch.ID, &model.MessageLink{
		TraceID: traceB, SpanID: "inv-consumer", Direction: model.MessageConsumed,
		Topic: "order.created", MessageID: "msg-42",
	}); err != nil {
		return fmt.Errorf("register message link: %w", err)
	}

	// 5) 重建 + 分类。
	summary, err := svc.RebuildAndClassify(ctx, tenant, batch.ID)
	if err != nil {
		return fmt.Errorf("rebuild: %w", err)
	}
	fmt.Printf("rebuild: traces=%d breakpoints=%d diag=%d auto=%d\n",
		summary.TraceCount, summary.TotalBreakpoints, summary.CreatedDiagnostics, summary.AutoClassified)
	if summary.TotalBreakpoints < 3 {
		return fmt.Errorf("expected >=3 breakpoints (orphan/time_conflict/propagation), got %d", summary.TotalBreakpoints)
	}

	// 验证四类断点都存在。
	viewA, err := svc.ChainOfTrace(ctx, tenant, batch.ID, traceA)
	if err != nil {
		return fmt.Errorf("chain of trace A: %w", err)
	}
	if !hasBreakpointKind(viewA.Breakpoints, model.BpOrphan) {
		return fmt.Errorf("expected orphan breakpoint in trace A")
	}
	if !hasBreakpointKind(viewA.Breakpoints, model.BpSamplingViolation) {
		return fmt.Errorf("expected sampling_violation breakpoint in trace A")
	}
	viewB, err := svc.ChainOfTrace(ctx, tenant, batch.ID, traceB)
	if err != nil {
		return fmt.Errorf("chain of trace B: %w", err)
	}
	if !hasBreakpointKind(viewB.Breakpoints, model.BpPropagationMissing) {
		return fmt.Errorf("expected propagation_missing breakpoint in trace B")
	}
	viewC, err := svc.ChainOfTrace(ctx, tenant, batch.ID, traceC)
	if err != nil {
		return fmt.Errorf("chain of trace C: %w", err)
	}
	if !hasBreakpointKind(viewC.Breakpoints, model.BpTimeConflict) {
		return fmt.Errorf("expected time_conflict breakpoint in trace C")
	}
	fmt.Println("breakpoints verified: orphan / sampling_violation / propagation_missing / time_conflict present")

	// 5) 风险评估：把断点、诊断严重度与链路状态汇总为可解释评分。
	risk, err := svc.AssessRisk(ctx, tenant, batch.ID)
	if err != nil {
		return fmt.Errorf("risk assessment: %w", err)
	}
	if risk.TotalPoints == 0 || len(risk.Findings) < 4 || risk.Severity == "" {
		return fmt.Errorf("risk assessment produced incomplete result: %+v", risk)
	}
	fmt.Printf("risk assessment: score=%d severity=%s findings=%d top_dimension=%s\n",
		risk.Normalized, risk.Severity, len(risk.Findings), risk.TopDimension)

	// 6) 确认一条诊断并规则化。
	diags, err := svc.ListDiagnostics(ctx, tenant, batch.ID, "", 50, 0)
	if err != nil {
		return fmt.Errorf("list diagnostics: %w", err)
	}
	if len(diags) == 0 {
		return fmt.Errorf("expected at least 1 diagnostic")
	}
	confirmed, err := svc.ConfirmDiagnostic(ctx, tenant, diags[0].ID, "smoke-tester")
	if err != nil {
		return fmt.Errorf("confirm diagnostic: %w", err)
	}
	rule, _, err := svc.RulifyDiagnostic(ctx, tenant, confirmed.ID, "smoke-rule", "smoke test rulification")
	if err != nil {
		return fmt.Errorf("rulify diagnostic: %w", err)
	}
	fmt.Printf("diagnostic confirmed=%s rulified rule=%s\n", confirmed.ID, rule.ID)

	// 7) 封存批次。
	snap, err := svc.SealBatch(ctx, tenant, batch.ID)
	if err != nil {
		return fmt.Errorf("seal batch: %w", err)
	}
	fmt.Printf("sealed: spans=%d breakpoints=%d policies=%d\n",
		snap.SpanCount, snap.BreakpointCount, len(snap.Policies))

	// 8) 重启恢复验证：关闭并重开数据库。
	if err := st.Close(); err != nil {
		return fmt.Errorf("close store: %w", err)
	}
	st2, err := store.Open(dbPath)
	if err != nil {
		return fmt.Errorf("reopen store: %w", err)
	}
	defer st2.Close()
	svc2 := service.New(st2)

	reopened, err := svc2.GetBatch(ctx, tenant, batch.ID)
	if err != nil {
		return fmt.Errorf("reopen batch: %w", err)
	}
	if reopened.Status != model.BatchSealed {
		return fmt.Errorf("expected sealed status after restart, got %s", reopened.Status)
	}
	if reopened.SpanCount != 7 {
		return fmt.Errorf("expected 7 unique spans after restart (duplicate merged as conflict), got %d", reopened.SpanCount)
	}
	// 断点与规则在重启后仍在。
	bpsAfter, err := svc2.ListBreakpoints(ctx, reopened.ID, 100)
	if err != nil {
		return fmt.Errorf("list breakpoints after restart: %w", err)
	}
	if len(bpsAfter) == 0 {
		return fmt.Errorf("expected breakpoints persisted across restart")
	}
	rulesAfter, err := svc2.ListRules(ctx, tenant, "")
	if err != nil {
		return fmt.Errorf("list rules after restart: %w", err)
	}
	if len(rulesAfter) == 0 {
		return fmt.Errorf("expected rules persisted across restart")
	}
	// 封存批次拒绝追加。
	if _, err := svc2.IngestSpans(ctx, tenant, batch.ID, []*model.SpanInput{
		{TraceID: traceA, SpanID: "late-span", Service: "payment-svc", Operation: "late", StartUs: 9000, EndUs: 9500, StatusCode: "ok"},
	}); err == nil {
		return fmt.Errorf("expected sealed append rejection")
	}
	// 恢复状态应无未完成批次。
	rec, err := svc2.RecoveryStatus(ctx, tenant)
	if err != nil {
		return fmt.Errorf("recovery status: %w", err)
	}
	if len(rec.IncompleteBatches) != 0 {
		return fmt.Errorf("expected no incomplete batches after restart, got %d", len(rec.IncompleteBatches))
	}
	fmt.Printf("restart recovery verified: batch=%s sealed spans=%d breakpoints=%d rules=%d\n",
		reopened.ID, reopened.SpanCount, len(bpsAfter), len(rulesAfter))
	return nil
}

// hasBreakpointKind 判断断点集合是否包含指定类型。
func hasBreakpointKind(bps []*model.Breakpoint, kind model.BreakpointKind) bool {
	for _, bp := range bps {
		if bp.Kind == kind {
			return true
		}
	}
	return false
}
