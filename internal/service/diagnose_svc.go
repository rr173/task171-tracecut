package service

import (
	"context"
	"fmt"

	"task171-tracecut/internal/diagnose"
	"task171-tracecut/internal/model"
	"task171-tracecut/internal/rules"
	"task171-tracecut/internal/store"
)

// diagnoseService 封装诊断确认/驳回/规则化与查询编排。
type diagnoseService struct {
	store *store.Store
	diag  *diagnose.Service
	rules *rules.Service
}

func newDiagnoseService(st *store.Store, dia *diagnose.Service, rul *rules.Service) *diagnoseService {
	return &diagnoseService{store: st, diag: dia, rules: rul}
}

// ListDiagnostics 按批次列出诊断（可按状态过滤）。
func (d *diagnoseService) ListDiagnostics(ctx context.Context, tenantID, batchID, status string, limit, offset int) ([]*model.Diagnostic, error) {
	if _, err := d.checkBatch(ctx, tenantID, batchID); err != nil {
		return nil, err
	}
	return d.store.ListDiagnostics(ctx, batchID, status, limit, offset)
}

// GetDiagnostic 读取诊断详情并装配证据。
func (d *diagnoseService) GetDiagnostic(ctx context.Context, tenantID, id string) (*model.Diagnostic, error) {
	diag, err := d.store.GetDiagnostic(ctx, id)
	if err != nil {
		return nil, err
	}
	if diag.TenantID != tenantID {
		return nil, model.Wrap(model.ErrCrossTenant, id, "diagnostic does not belong to tenant")
	}
	assembler := diagnose.NewEvidenceAssembler(d.store)
	if err := assembler.Assemble(ctx, diag); err != nil {
		return nil, err
	}
	return diag, nil
}

// ConfirmDiagnostic 确认诊断。
func (d *diagnoseService) ConfirmDiagnostic(ctx context.Context, tenantID, id, by string) (*model.Diagnostic, error) {
	diag, err := d.store.GetDiagnostic(ctx, id)
	if err != nil {
		return nil, err
	}
	if diag.TenantID != tenantID {
		return nil, model.Wrap(model.ErrCrossTenant, id, "diagnostic does not belong to tenant")
	}
	return d.diag.Confirm(ctx, id, by)
}

// RejectDiagnostic 驳回诊断。
func (d *diagnoseService) RejectDiagnostic(ctx context.Context, tenantID, id, by string) (*model.Diagnostic, error) {
	diag, err := d.store.GetDiagnostic(ctx, id)
	if err != nil {
		return nil, err
	}
	if diag.TenantID != tenantID {
		return nil, model.Wrap(model.ErrCrossTenant, id, "diagnostic does not belong to tenant")
	}
	return d.diag.Reject(ctx, id, by)
}

// RulifyDiagnostic 把已确认诊断规则化。
func (d *diagnoseService) RulifyDiagnostic(ctx context.Context, tenantID, id, ruleName, reason string) (*model.RuleException, *model.Diagnostic, error) {
	diag, err := d.store.GetDiagnostic(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	if diag.TenantID != tenantID {
		return nil, nil, model.Wrap(model.ErrCrossTenant, id, "diagnostic does not belong to tenant")
	}
	return d.diag.Rulify(ctx, id, ruleName, reason)
}

// MatchRule 测试断点特征对规则库的匹配（自动归类试运行）。
func (d *diagnoseService) MatchRule(ctx context.Context, tenantID string, bp *model.Breakpoint) (*RuleMatchResult, error) {
	rule, err := d.rules.MatchAutoClassify(ctx, tenantID, bp)
	if err != nil {
		return nil, err
	}
	res := &RuleMatchResult{Matched: rule != nil}
	if rule != nil {
		res.RuleID = rule.ID
		res.RuleName = rule.Name
		res.AutoClassify = rule.AutoClassify
		res.Reason = rule.Reason
	}
	explain, err := d.rules.MatchExplain(ctx, tenantID, bp)
	if err == nil {
		res.Explain = explain
	}
	return res, nil
}

// RuleMatchResult 描述一次规则匹配测试的结果。
type RuleMatchResult struct {
	Matched      bool   `json:"matched"`
	RuleID       string `json:"rule_id,omitempty"`
	RuleName     string `json:"rule_name,omitempty"`
	AutoClassify bool   `json:"auto_classify"`
	Reason       string `json:"reason,omitempty"`
	Explain      string `json:"explain"`
}

// checkBatch 校验批次租户归属。
func (d *diagnoseService) checkBatch(ctx context.Context, tenantID, batchID string) (*model.Batch, error) {
	batch, err := d.store.GetBatch(ctx, batchID)
	if err != nil {
		return nil, err
	}
	if batch.TenantID != tenantID {
		return nil, model.Wrap(model.ErrCrossTenant, batchID,
			fmt.Sprintf("batch %s does not belong to tenant %s", batchID, tenantID))
	}
	return batch, nil
}
