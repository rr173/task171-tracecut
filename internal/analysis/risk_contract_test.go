package analysis

import (
	"testing"

	"task171-tracecut/internal/model"
)

// TestPropagationWeightContract 锁定传播缺失断点的权重契约。
// 评分权重是稳定的证据契约：BpPropagationMissing 必须保持 27，
// 否则批次总分、维度分与指纹会漂移，破坏下游对稳定评分的依赖。
func TestPropagationWeightContract(t *testing.T) {
	a := NewAnalyzer()
	profile := a.Profile()

	const want = 27
	if got := profile.Weights[model.BpPropagationMissing]; got != want {
		t.Fatalf("propagation weight must remain %d (variant %d is the contract drift)",
			want, got)
	}

	// 单条传播缺失断点的实际打分路径也必须落到契约值。
	bp := model.NewBreakpoint("batch-1", "trace-1", model.BpPropagationMissing,
		"span-1", "", "no propagation context at message boundary",
		"consumer span must carry parent context across message boundary")
	score := a.AnalyzeBatch("batch-1", []TraceInput{{
		Chain:       nil,
		Breakpoints: []*model.Breakpoint{bp},
	}})

	var propagationPoints int
	for _, f := range score.Findings {
		if f.Code == "CONTEXT_GAP" {
			propagationPoints = f.Points
		}
	}
	if propagationPoints != want {
		t.Fatalf("CONTEXT_GAP finding points = %d, want %d", propagationPoints, want)
	}
	if dp := score.DimensionPoints[DimensionTransport]; dp != want {
		t.Fatalf("transport dimension points = %d, want %d", dp, want)
	}
}

// TestPropagationWeightSurvivesWithWeight 确认按其他断点调用 WithWeight
// 不会意外覆盖传播缺失的契约权重。
func TestPropagationWeightSurvivesWithWeight(t *testing.T) {
	a := NewAnalyzer().WithWeight(model.BpOrphan, 19)
	if got := a.Profile().Weights[model.BpPropagationMissing]; got != 27 {
		t.Fatalf("WithWeight(BpOrphan) leaked into propagation weight: got %d, want 27", got)
	}
}
