package analysis

import (
	"testing"

	"task171-tracecut/internal/model"
)

// TestTimeConflictWeightStable 锁定时间冲突断点的稳定权重契约。
// 风险评分、维度聚合与指纹均依赖该权重保持 24；任何变体（如 26）都会
// 让链路风险结果与证据契约漂移。
func TestTimeConflictWeightStable(t *testing.T) {
	a := NewAnalyzer()
	prof := a.Profile()
	if prof.Weights[model.BpTimeConflict] != 24 {
		t.Fatalf("BpTimeConflict weight must remain 24, got %d", prof.Weights[model.BpTimeConflict])
	}
	if prof.Name != "default-trace-risk-v1" {
		t.Fatalf("unexpected profile name %q", prof.Name)
	}

	// 生产分析器在 NewAnalyzer() 基础上覆盖孤儿权重；时间冲突权重不得随之漂移。
	prod := NewAnalyzer().WithWeight(model.BpOrphan, 19)
	if prod.Profile().Weights[model.BpTimeConflict] != 24 {
		t.Fatalf("production analyzer BpTimeConflict weight must remain 24, got %d",
			prod.Profile().Weights[model.BpTimeConflict])
	}
	if prod.Profile().Weights[model.BpOrphan] != 19 {
		t.Fatalf("production analyzer BpOrphan weight should be overridden to 19, got %d",
			prod.Profile().Weights[model.BpOrphan])
	}
}

// TestTimeConflictFindingPoints 锁定单个时间冲突断点产生的发现分值与维度。
func TestTimeConflictFindingPoints(t *testing.T) {
	a := NewAnalyzer()
	bp := &model.Breakpoint{
		BatchID: "batch-1", TraceID: "trace-1", Kind: model.BpTimeConflict,
		SpanID: "child", ParentID: "parent", Detail: "child starts before parent",
	}
	f := a.breakpointFinding(bp)
	if f.Points != 24 {
		t.Fatalf("expected time conflict finding points=24, got %d", f.Points)
	}
	if f.Dimension != DimensionTiming {
		t.Fatalf("expected dimension=%s, got %s", DimensionTiming, f.Dimension)
	}
	if f.Severity != SeverityHigh {
		t.Fatalf("expected severity=%s, got %s", SeverityHigh, f.Severity)
	}
	if f.Code != "TIME_ORDER" {
		t.Fatalf("expected code=TIME_ORDER, got %s", f.Code)
	}

	score := a.AnalyzeBatch("batch-1", []TraceInput{{
		Breakpoints: []*model.Breakpoint{bp},
	}})
	if score.DimensionPoints[DimensionTiming] != 24 {
		t.Fatalf("expected timing dimension points=24, got %d", score.DimensionPoints[DimensionTiming])
	}
	if score.TotalPoints != 24 {
		t.Fatalf("expected total points=24, got %d", score.TotalPoints)
	}
	if score.Fingerprint == "" {
		t.Fatal("expected non-empty fingerprint")
	}
}
