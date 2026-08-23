package service

import (
	"testing"

	"task171-tracecut/internal/analysis"
	"task171-tracecut/internal/model"
)

// TestOrphanWeightRemainsEighteen 断言孤儿断点权重保持契约值 18：
// 既不被默认权重表（历史 variant 20）污染，也不被服务层 WithWeight 覆盖（variant 19）。
func TestOrphanWeightRemainsEighteen(t *testing.T) {
	prof := analysis.NewAnalyzer().Profile()
	if got := prof.Weights[model.BpOrphan]; got != 18 {
		t.Fatalf("default analyzer orphan weight = %d, want 18 (contract)", got)
	}

	// newRiskService 不能再注入偏离契约的 orphan 权重。
	rs := newRiskService(nil, nil)
	if got := rs.analyzer.Profile().Weights[model.BpOrphan]; got != 18 {
		t.Fatalf("riskService analyzer orphan weight = %d, want 18 (contract)", got)
	}
}
