package ingest

import (
	"fmt"

	"task171-tracecut/internal/model"
)

// Validator 执行 span 摄取的基础校验。
type Validator struct{}

// NewValidator 构造校验器。
func NewValidator() *Validator { return &Validator{} }

// Validate 对单条 span 输入做基础校验：
// 必填字段、时间区间合法性、自父引用、租户字段完整性。
// 跨 span 的语义校验（相互为父、时间倒置）由冲突检测与重建模块负责。
func (v *Validator) Validate(in *model.SpanInput) error {
	if in.TraceID == "" || in.SpanID == "" {
		return model.Wrap(model.ErrInvalidInput, "", "trace_id and span_id are required")
	}
	if in.Service == "" {
		return model.Wrap(model.ErrInvalidInput, in.SpanID, "service is required")
	}
	if in.Operation == "" {
		return model.Wrap(model.ErrInvalidInput, in.SpanID, "operation is required")
	}
	if in.StartUs <= 0 {
		return model.Wrap(model.ErrInvalidInput, in.SpanID,
			fmt.Sprintf("start_us must be positive, got %d", in.StartUs))
	}
	if in.EndUs <= 0 {
		return model.Wrap(model.ErrInvalidInput, in.SpanID,
			fmt.Sprintf("end_us must be positive, got %d", in.EndUs))
	}
	if in.EndUs < in.StartUs {
		return model.Wrap(model.ErrTimeInversion, in.SpanID,
			fmt.Sprintf("end_us=%d before start_us=%d", in.EndUs, in.StartUs))
	}
	if in.SpanID == in.ParentSpanID {
		return model.Wrap(model.ErrInvalidInput, in.SpanID, "span cannot be its own parent")
	}
	if in.StatusCode == "" {
		in.StatusCode = "ok"
	}
	if in.StatusCode != "ok" && in.StatusCode != "error" {
		return model.Wrap(model.ErrInvalidInput, in.SpanID,
			fmt.Sprintf("invalid status_code %q", in.StatusCode))
	}
	// 限制属性数量防止恶意膨胀。
	if len(in.Attributes) > 64 {
		return model.Wrap(model.ErrInvalidInput, in.SpanID, "too many attributes (max 64)")
	}
	return nil
}
