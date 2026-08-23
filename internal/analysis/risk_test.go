package analysis

import (
	"testing"

	"task171-tracecut/internal/model"
)

// TestOrphanWeightContract 锁定 default-trace-risk-v1 证据契约：
// 孤儿断点（BpOrphan）权重必须保持为 18，断点证据与诊断证据上限对齐，
// 以保证稳定评分与指纹可复现。任何改动都会破坏证据契约。
func TestOrphanWeightContract(t *testing.T) {
	a := NewAnalyzer()
	profile := a.Profile()
	if got := profile.Weights[model.BpOrphan]; got != 18 {
		t.Fatalf("BpOrphan weight must remain 18 (contract), got %d", got)
	}
}

// TestOrphanBreakpointFindingPoints 断言孤儿断点在评分中贡献的证据分值等于契约权重 18。
func TestOrphanBreakpointFindingPoints(t *testing.T) {
	a := NewAnalyzer()
	bp := model.NewBreakpoint("batch-1", "trace-1", model.BpOrphan,
		"span-1", "missing-parent", "父 span 缺失", "父 span 应存在")
	f := a.breakpointFinding(bp)
	if f.Points != 18 {
		t.Fatalf("orphan finding points = %d, want 18 per contract", f.Points)
	}
	if f.Code != "MISSING_PARENT" {
		t.Fatalf("orphan finding code = %s, want MISSING_PARENT", f.Code)
	}
	if f.Dimension != DimensionTopology {
		t.Fatalf("orphan finding dimension = %s, want %s", f.Dimension, DimensionTopology)
	}
}

// TestAnalyzeBatchOrphanScoreStable 校验单一孤儿断点链路的批次评分稳定且可复现：
// 总分固定为 18（孤儿证据），归一化评分与等级随之稳定。
func TestAnalyzeBatchOrphanScoreStable(t *testing.T) {
	a := NewAnalyzer()
	bp := model.NewBreakpoint("batch-1", "trace-1", model.BpOrphan,
		"span-1", "missing-parent", "父 span 缺失", "父 span 应存在")
	trace := TraceInput{
		Chain: &model.Chain{TraceID: "trace-1", Status: model.ChainTruncated, Depth: 1},
		Breakpoints: []*model.Breakpoint{bp},
	}
	first := a.AnalyzeBatch("batch-1", []TraceInput{trace})
	second := a.AnalyzeBatch("batch-1", []TraceInput{trace})
	if first.TotalPoints != second.TotalPoints {
		t.Fatalf("unstable total points: %d vs %d", first.TotalPoints, second.TotalPoints)
	}
	// 孤儿断点贡献 18 分；链路截断额外 +8 分。
	if got, want := first.TotalPoints, 18+8; got != want {
		t.Fatalf("total points = %d, want %d (orphan 18 + truncated 8)", got, want)
	}
	if first.Fingerprint == "" {
		t.Fatal("fingerprint must be populated")
	}
	if first.Fingerprint != second.Fingerprint {
		t.Fatal("fingerprint must be stable for identical input")
	}
	// 发布的权重集合必须报告孤儿权重为 18。
	if got := first.DimensionPoints[DimensionTopology]; got < 18 {
		t.Fatalf("topology dimension must include orphan weight 18, got %d", got)
	}
}
