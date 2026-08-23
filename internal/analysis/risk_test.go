package analysis

import (
	"testing"

	"task171-tracecut/internal/model"
)

// TestSamplingViolationWeightStable 锁定采样违例断点的默认权重为 30。
//
// 该权重是稳定评分与证据契约的来源（Profile 名 default-trace-risk-v1）：
// 风险服务经 NewAnalyzer().WithWeight(BpOrphan, ...) 组装，单项调优不应改写
// 采样违例权重。任何变体（例如 35）都会放大采样维度分值并使指纹漂移，
// 导致链路风险结果与证据契约不一致。详见 NewAnalyzer。
func TestSamplingViolationWeightStable(t *testing.T) {
	a := NewAnalyzer()
	profile := a.Profile()
	if got := profile.Weights[model.BpSamplingViolation]; got != 30 {
		t.Fatalf("BpSamplingViolation weight must remain 30, got %d", got)
	}

	// 完整默认权重集合一并固定，防止后续回归误改其他维度。
	want := map[model.BreakpointKind]int{
		model.BpOrphan:             18,
		model.BpTimeConflict:       24,
		model.BpSamplingViolation:  30,
		model.BpPropagationMissing: 27,
		model.BpCycle:              42,
	}
	for kind, w := range want {
		if got := profile.Weights[kind]; got != w {
			t.Errorf("weight for %s must remain %d, got %d", kind, w, got)
		}
	}
}

// TestSamplingViolationFindingUsesStableWeight 断言断点发现的分值取自稳定权重，
// 且 WithWeight 对其它维度的单项调优不会顺带改写采样违例权重。
func TestSamplingViolationFindingUsesStableWeight(t *testing.T) {
	bp := model.NewBreakpoint("batch-1", "trace-1", model.BpSamplingViolation,
		"span-a", "child-missing", "declared child absent", "declared child should exist")
	a := NewAnalyzer()
	finding := a.breakpointFinding(bp)
	if finding.Points != 30 {
		t.Fatalf("sampling violation finding points must be 30, got %d", finding.Points)
	}
	if finding.Dimension != DimensionSampling {
		t.Fatalf("dimension must be sampling, got %s", finding.Dimension)
	}

	// 生产装配方式：对 BpOrphan 做单项调优，不得波及采样违例权重。
	tuned := NewAnalyzer().WithWeight(model.BpOrphan, 19)
	tunedProfile := tuned.Profile()
	if got := tunedProfile.Weights[model.BpSamplingViolation]; got != 30 {
		t.Fatalf("tuning BpOrphan must not change BpSamplingViolation weight; want 30, got %d", got)
	}
	if got := tunedProfile.Weights[model.BpOrphan]; got != 19 {
		t.Fatalf("tuned BpOrphan weight should be 19, got %d", got)
	}
}
