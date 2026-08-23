package policy

import (
	"context"
	"fmt"

	"task171-tracecut/internal/model"
)

// Violation 表示一次采样违例的检测结果：
// 策略要求保留某类 span（如错误请求必须保留），但链路中缺失对应的子 span。
type Violation struct {
	TraceID       string              `json:"trace_id"`
	ParentSpanID  string              `json:"parent_span_id"`
	MissingOp     string              `json:"missing_operation"`
	ExpectedBy    *model.SamplingPolicy `json:"expected_by"`
	Detail        string              `json:"detail"`
	Expectation   string              `json:"expectation"`
}

// ViolationDetector 基于策略解释链路中缺失的 span 是否构成采样违例。
type ViolationDetector struct {
	svc *Service
}

// NewViolationDetector 构造违例检测器。
func NewViolationDetector(s *Service) *ViolationDetector {
	return &ViolationDetector{svc: s}
}

// DetectMissing 在重建阶段检查：父 span 已经按策略保留，但其子 span
// （期望的后续操作）没有出现在链路中。若父 span 命中 KeepError 策略
// 且携带错误状态，则子链缺失构成采样违例。
//
// 参数：
//   - parent: 已保留的父 span；
//   - childOp: 期望出现但缺失的子操作名；
//   - childrenFound: 实际出现的子 span 集合（用于排除误报）。
func (d *ViolationDetector) DetectMissing(ctx context.Context, tenantID string,
	parent *model.Span, childOp string, childrenFound map[string]bool) (*Violation, error) {
	// 若子操作已在链中，不构成缺失。
	if childrenFound[childOp] {
		return nil, nil
	}
	// 父 span 是否命中策略。
	pol, err := d.svc.Resolve(ctx, tenantID, parent.Service, parent.Operation)
	if err != nil {
		return nil, err
	}
	expected := pol != nil && pol.Matches(parent.Service, parent.Operation)
	if !expected {
		return nil, nil
	}
	// 策略要求保留错误，父 span 是错误，且子操作缺失 → 采样违例。
	if pol.KeepError && parent.IsError() {
		return &Violation{
			TraceID:      parent.TraceID,
			ParentSpanID: parent.SpanID,
			MissingOp:    childOp,
			ExpectedBy:   pol,
			Detail: fmt.Sprintf("policy %q (KeepError) requires retention of error request, "+
				"but child operation %q is missing from the chain", pol.Name, childOp),
			Expectation: "child span should exist unless explicitly sampled out",
		}, nil
	}
	return nil, nil
}

// Explain 输出策略对某 span 的采样解释（供诊断证据与调试使用）。
func (d *ViolationDetector) Explain(ctx context.Context, tenantID string, sp *model.Span) (string, error) {
	kept, pol, err := d.svc.Evaluate(ctx, tenantID, sp)
	if err != nil {
		return "", err
	}
	if pol == nil {
		return "no policy matched; span kept by default", nil
	}
	reason := fmt.Sprintf("policy %q (priority=%d) matched service=%q op=%q",
		pol.Name, pol.Priority, sp.Service, sp.Operation)
	if kept {
		if sp.IsError() && pol.KeepError {
			return reason + "; error retention enforced", nil
		}
		return reason + "; kept by sampling decision", nil
	}
	return reason + "; dropped by sampling decision", nil
}
