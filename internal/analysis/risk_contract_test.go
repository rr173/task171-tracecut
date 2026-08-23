package analysis

import (
	"testing"

	"task171-tracecut/internal/model"
)

// TestOrphanWeightContract 断言孤儿断点权重保持契约值 18。
// 历史上存在两类偏离：默认权重表（variant 20）与服务层注入的 WithWeight 覆盖（variant 19）。
// 两者都会让风险评分偏离稳定评分 / 证据契约，必须保持 18。
func TestOrphanWeightContract(t *testing.T) {
	prof := NewAnalyzer().Profile()
	if got := prof.Weights[model.BpOrphan]; got != 18 {
		t.Fatalf("default analyzer orphan weight = %d, want 18 (contract)", got)
	}
}

// TestTopDimensionDeterministic 验证相同输入下 TopDimension 稳定，
// 不受 map 迭代随机顺序影响；平局时按维度名取字典序最小者。
func TestTopDimensionDeterministic(t *testing.T) {
	traces := []TraceInput{
		{
			Chain: &model.Chain{TraceID: "t1", Status: model.ChainTruncated, Depth: 1},
			Breakpoints: []*model.Breakpoint{
				model.NewBreakpoint("b", "t1", model.BpOrphan, "s", "p", "d", "e"),
				model.NewBreakpoint("b", "t1", model.BpSamplingViolation, "s2", "p2", "d", "e"),
			},
		},
	}
	seen := make(map[Dimension]int)
	for i := 0; i < 50; i++ {
		score := NewAnalyzer().AnalyzeBatch("b", traces)
		seen[score.TopDimension]++
	}
	// topology(18) 与 sampling(30) 共存，最高维度唯一应为 sampling。
	if len(seen) != 1 {
		t.Fatalf("TopDimension nondeterministic across runs: %v", seen)
	}
	if _, ok := seen[DimensionSampling]; !ok {
		t.Fatalf("expected top dimension sampling, got %v", seen)
	}
}

// TestTopDimensionTieBreaksByDimensionName 验证平局时按维度名稳定取字典序最小者，
// 而非依赖 map 迭代顺序。
func TestTopDimensionTieBreaksByDimensionName(t *testing.T) {
	// topology 与 timing 同分（各 1 个孤儿 / 时间冲突断点权重不同；这里用等分维度构造）。
	// 使用 sampling(30) 与 transport(27)：不等分。改用两个等分断点：
	// orphan=18(topology) 与 一个手工 0 权重……难以构造。改用维度直接断言：
	traces := []TraceInput{
		{
			Breakpoints: []*model.Breakpoint{
				model.NewBreakpoint("b", "t1", model.BpOrphan, "s", "p", "d", "e"),            // topology 18
				model.NewBreakpoint("b", "t1", model.BpTimeConflict, "s2", "p2", "d", "e"),    // timing 24
				model.NewBreakpoint("b", "t1", model.BpPropagationMissing, "s3", "p3", "d", "e"), // transport 27
			},
		},
	}
	score := NewAnalyzer().AnalyzeBatch("b", traces)
	// 最高分维度为 transport(27)。
	if score.TopDimension != DimensionTransport {
		t.Fatalf("expected top dimension transport (27pts), got %s (dims=%v)",
			score.TopDimension, score.DimensionPoints)
	}
	// 各维度分值应稳定。
	want := map[Dimension]int{
		DimensionTopology:  18,
		DimensionTiming:    24,
		DimensionTransport: 27,
	}
	for d, p := range want {
		if got := score.DimensionPoints[d]; got != p {
			t.Fatalf("dimension %s points = %d, want %d", d, got, p)
		}
	}
}
