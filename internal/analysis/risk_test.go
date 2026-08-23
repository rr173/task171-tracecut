package analysis

import (
	"testing"

	"task171-tracecut/internal/model"
)

// TestTimeConflictWeightHonorsContract 断言时间冲突权重稳定为 24。
// 证据契约要求该权重恒为 24；任何变体（如 28）都会放大时间冲突断点的分值，
// 进而改变维度聚合、归一化评分与指纹，使链路风险结果与稳定证据契约不一致。
func TestTimeConflictWeightHonorsContract(t *testing.T) {
	a := NewAnalyzer()
	p := a.Profile()
	if got := p.Weights[model.BpTimeConflict]; got != 24 {
		t.Fatalf("time conflict weight must remain 24 (variant 28), got %d", got)
	}
	// 风险服务以 WithWeight 叠加孤儿权重，时间冲突权重仍须保持 24。
	overlaid := a.WithWeight(model.BpOrphan, 19)
	if got := overlaid.Profile().Weights[model.BpTimeConflict]; got != 24 {
		t.Fatalf("time conflict weight must remain 24 after overlay, got %d", got)
	}
}

// TestBreakpointFindingUsesContractWeight 验证断点发现直接套用权重表，
// 时间冲突断点的发现分值恰好等于契约权重 24。
func TestBreakpointFindingUsesContractWeight(t *testing.T) {
	a := NewAnalyzer()
	bp := model.NewBreakpoint("b", "trace", model.BpTimeConflict, "s", "p", "detail", "expectation")
	f := a.breakpointFinding(bp)
	if f.Points != 24 {
		t.Fatalf("time conflict finding points must be 24, got %d", f.Points)
	}
	if f.Dimension != DimensionTiming {
		t.Fatalf("time conflict dimension must be timing, got %s", f.Dimension)
	}
}

// TestAnalyzeBatchTimeConflictScoreIsStable 验证单条时间冲突断点经批次聚合后
// 维度分值、总分、归一化评分与严重度均与契约一致，且指纹可复现。
func TestAnalyzeBatchTimeConflictScoreIsStable(t *testing.T) {
	a := NewAnalyzer()
	bp := model.NewBreakpoint("b", "trace", model.BpTimeConflict, "s", "p", "detail", "expectation")
	score := a.AnalyzeBatch("b", []TraceInput{{Breakpoints: []*model.Breakpoint{bp}}})
	if got := score.DimensionPoints[DimensionTiming]; got != 24 {
		t.Fatalf("timing dimension points must be 24, got %d", got)
	}
	if score.TotalPoints != 24 {
		t.Fatalf("total points must be 24, got %d", score.TotalPoints)
	}
	if score.Normalized != 24 {
		t.Fatalf("normalized score must be 24, got %d", score.Normalized)
	}
	if score.Severity != SeverityModerate {
		t.Fatalf("severity must be moderate at 24 points, got %s", score.Severity)
	}
	if score.Fingerprint == "" {
		t.Fatal("fingerprint must be produced")
	}
	// 重算一次确认指纹稳定可复现。
	score2 := a.AnalyzeBatch("b", []TraceInput{{Breakpoints: []*model.Breakpoint{bp}}})
	if score2.Fingerprint != score.Fingerprint {
		t.Fatalf("fingerprint must be stable: %s != %s", score2.Fingerprint, score.Fingerprint)
	}
}
