// Package diagnose 实现诊断模块：把重建阶段发现的断点分类为可解释的
// 诊断结论（候选 → 确认/驳回 → 规则化），生成证据链（事实/期望/推断），
// 并支持按规则自动归类可复现断点。
package diagnose

import (
	"context"
	"fmt"

	"task171-tracecut/internal/model"
	"task171-tracecut/internal/store"
)

// Service 是诊断模块的外观。
type Service struct {
	store      *store.Store
	classifier *Classifier
}

// NewService 构造诊断服务。
func NewService(st *store.Store) *Service {
	return &Service{
		store:      st,
		classifier: NewClassifier(),
	}
}

// ClassifyTrace 对某 trace 的全部断点生成候选诊断（自动规则匹配优先）。
// 返回新生成的诊断列表（不含已存在的重复诊断）。
func (s *Service) ClassifyTrace(ctx context.Context, batch *model.Batch,
	traceID string, breakpoints []*model.Breakpoint) ([]*model.Diagnostic, error) {
	if len(breakpoints) == 0 {
		return nil, nil
	}
	// 已存在的诊断用于去重（同 trace+kind+span 不重复生成）。
	existing, err := s.store.ListDiagnosticsByTrace(ctx, batch.ID, traceID)
	if err != nil {
		return nil, err
	}
	seen := make(map[string]bool)
	for _, d := range existing {
		seen[string(d.Kind)+"|"+d.SpanID+"|"+d.ParentID] = true
	}

	created := make([]*model.Diagnostic, 0)
	for _, bp := range breakpoints {
		key := string(bp.Kind) + "|" + bp.SpanID + "|" + bp.ParentID
		if seen[key] {
			continue
		}
		diag := s.classifier.Classify(batch, traceID, bp)
		if diag == nil {
			continue
		}
		if err := s.store.CreateDiagnostic(ctx, diag); err != nil {
			return nil, fmt.Errorf("create diagnostic: %w", err)
		}
		created = append(created, diag)
	}
	return created, nil
}

// Confirm 确认诊断（工程师认可）。
func (s *Service) Confirm(ctx context.Context, id, by string) (*model.Diagnostic, error) {
	d, err := s.store.GetDiagnostic(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := d.Confirm(by); err != nil {
		return nil, err
	}
	if err := s.store.UpdateDiagnostic(ctx, d); err != nil {
		return nil, err
	}
	return d, nil
}

// Reject 驳回诊断（工程师认为误报）。
func (s *Service) Reject(ctx context.Context, id, by string) (*model.Diagnostic, error) {
	d, err := s.store.GetDiagnostic(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := d.Reject(by); err != nil {
		return nil, err
	}
	if err := s.store.UpdateDiagnostic(ctx, d); err != nil {
		return nil, err
	}
	return d, nil
}

// Rulify 把已确认诊断规则化为规则例外，返回生成的规则。
func (s *Service) Rulify(ctx context.Context, id, ruleName, reason string) (*model.RuleException, *model.Diagnostic, error) {
	d, err := s.store.GetDiagnostic(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	if d.Status != model.DiagConfirmed {
		return nil, nil, model.Wrap(model.ErrBadState, d.ID,
			fmt.Sprintf("diagnostic must be confirmed before rulify, current=%s", d.Status))
	}
	rule := model.NewRuleException(d.TenantID, ruleName, d.Kind,
		patternOf(d.Service), patternOf(d.Operation), reason, true)
	rule.SourceDiagnostics = append(rule.SourceDiagnostics, d.ID)
	if err := s.store.CreateRule(ctx, rule); err != nil {
		return nil, nil, fmt.Errorf("create rule: %w", err)
	}
	if err := d.Rulify(rule.ID); err != nil {
		return nil, nil, err
	}
	if err := s.store.UpdateDiagnostic(ctx, d); err != nil {
		return nil, nil, err
	}
	return rule, d, nil
}

// patternOf 把具体服务/操作名转换为宽松匹配模式（诊断规则化用）。
func patternOf(name string) string {
	if name == "" {
		return "*"
	}
	return name + "-*"
}
