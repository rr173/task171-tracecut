package diagnose

import (
	"fmt"

	"task171-tracecut/internal/model"
)

// Classifier 把断点映射为带严重度与证据链的诊断结论。
type Classifier struct{}

// NewClassifier 构造分类器。
func NewClassifier() *Classifier { return &Classifier{} }

// severityByKind 定义断点类型 → 严重度（1-5，5 最高）。
// 采样违例与传播缺失通常直接影响链路完整性，严重度较高；
// 孤儿断点视情况可能是正常采样，严重度中等。
var severityByKind = map[model.BreakpointKind]int{
	model.BpOrphan:             3,
	model.BpTimeConflict:       4,
	model.BpSamplingViolation:  5,
	model.BpPropagationMissing: 4,
	model.BpCycle:              5,
}

// Classify 基于断点生成候选诊断，并填充证据链：
//   - 事实（fact）：断点自身的可观测字段；
//   - 期望（expectation）：系统对链路的预期；
//   - 推断（inference）：成因归类（服务故障 / 采样丢弃 / 上下文传播缺失）。
func (c *Classifier) Classify(batch *model.Batch, traceID string, bp *model.Breakpoint) *model.Diagnostic {
	summary := c.summarize(bp)
	diag := model.NewDiagnostic(batch.ID, batch.TenantID, traceID, bp,
		severityByKind[bp.Kind], summary)
	diag.Service = bp.Service
	diag.Operation = bp.Operation

	// 事实证据。
	diag.AddEvidence("kind", string(bp.Kind), "fact")
	if bp.SpanID != "" {
		diag.AddEvidence("span_id", bp.SpanID, "fact")
	}
	if bp.ParentID != "" {
		diag.AddEvidence("expected_parent", bp.ParentID, "fact")
	}
	if bp.Detail != "" {
		diag.AddEvidence("detail", bp.Detail, "fact")
	}
	// 期望证据。
	if bp.Expectation != "" {
		diag.AddEvidence("expectation", bp.Expectation, "expectation")
	}
	// 推断证据：成因归类。
	diag.AddEvidence("cause", c.causeOf(bp.Kind), "inference")
	diag.AddEvidence("impact", c.impactOf(bp.Kind), "inference")
	return diag
}

// summarize 生成诊断摘要。
func (c *Classifier) summarize(bp *model.Breakpoint) string {
	where := "trace " + bp.TraceID
	if bp.SpanID != "" {
		where += " span " + bp.SpanID
	}
	switch bp.Kind {
	case model.BpOrphan:
		return fmt.Sprintf("orphan span at %s: parent %s missing", where, bp.ParentID)
	case model.BpTimeConflict:
		return fmt.Sprintf("time conflict at %s", where)
	case model.BpSamplingViolation:
		return fmt.Sprintf("sampling violation at %s: expected span dropped", where)
	case model.BpPropagationMissing:
		return fmt.Sprintf("propagation context missing at %s (message boundary)", where)
	case model.BpCycle:
		return fmt.Sprintf("cycle detected at %s", where)
	default:
		return fmt.Sprintf("breakpoint at %s", where)
	}
}

// causeOf 输出断点的成因归类（与目标用户的三分类对应）。
func (c *Classifier) causeOf(kind model.BreakpointKind) string {
	switch kind {
	case model.BpSamplingViolation:
		return "sampling policy violation"
	case model.BpPropagationMissing:
		return "context propagation failure"
	case model.BpOrphan:
		return "missing parent (likely sampling drop or data loss)"
	case model.BpTimeConflict:
		return "clock skew or instrumentation error"
	case model.BpCycle:
		return "instrumentation error producing cyclic parentage"
	default:
		return "unknown"
	}
}

// impactOf 输出断点对链路完整性的影响。
func (c *Classifier) impactOf(kind model.BreakpointKind) string {
	switch kind {
	case model.BpOrphan:
		return "subtree disconnected; downstream causation cannot be verified"
	case model.BpTimeConflict:
		return "timeline inconsistent; latency attribution unreliable"
	case model.BpSamplingViolation:
		return "error paths not retained; SLO coverage gap"
	case model.BpPropagationMissing:
		return "cross-service requests appear as isolated spans; blame attribution broken"
	case model.BpCycle:
		return "whole trace topology invalid; rebuild must stop"
	default:
		return "unknown"
	}
}
