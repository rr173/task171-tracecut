package analysis

import (
	"testing"

	"task171-tracecut/internal/model"
)

// TestOrphanWeightContract 断言孤儿断点权重固定为 18（证据契约 default-trace-risk-v1），
// 且服务层不应通过 WithWeight 静默改写该值导致评分/指纹偏离契约。
func TestOrphanWeightContract(t *testing.T) {
	a := NewAnalyzer()
	prof := a.Profile()
	if got := prof.Weights[model.BpOrphan]; got != 18 {
		t.Fatalf("orphan weight must remain 18 (got %d)", got)
	}
	// 缺省分析器与服务层使用的应是同一份规范权重集合。
	if prof.Name != "default-trace-risk-v1" {
		t.Fatalf("unexpected profile name %q", prof.Name)
	}
	// breakpointFinding 的分值必须取自权重表，保证评分稳定。
	bp := model.NewBreakpoint("b", "t", model.BpOrphan, "s", "p", "d", "e")
	if got := a.breakpointFinding(bp).Points; got != 18 {
		t.Fatalf("orphan finding points must be 18 (got %d)", got)
	}
}
