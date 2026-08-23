package service

import (
	"context"

	"task171-tracecut/internal/analysis"
	"task171-tracecut/internal/ingest"
	"task171-tracecut/internal/model"
)

// —— 以下方法为 HTTP 层暴露的业务门面，统一挂在 *Service 上 ——

// CreateBatch 创建批次。
func (s *Service) CreateBatch(ctx context.Context, tenantID, name, description string) (*model.Batch, error) {
	return s.batch.CreateBatch(ctx, tenantID, name, description)
}

// GetBatch 读取批次。
func (s *Service) GetBatch(ctx context.Context, tenantID, batchID string) (*model.Batch, error) {
	return s.batch.GetBatch(ctx, tenantID, batchID)
}

// ListBatches 分页列出批次。
func (s *Service) ListBatches(ctx context.Context, tenantID string, limit, offset int) ([]*model.Batch, error) {
	return s.batch.ListBatches(ctx, tenantID, limit, offset)
}

// IngestSpans 追加 span。
func (s *Service) IngestSpans(ctx context.Context, tenantID, batchID string, inputs []*model.SpanInput) (*ingest.IngestResult, error) {
	return s.batch.IngestSpans(ctx, tenantID, batchID, inputs)
}

// RegisterMessageLink 登记消息传播关联。
func (s *Service) RegisterMessageLink(ctx context.Context, tenantID, batchID string, link *model.MessageLink) error {
	return s.batch.RegisterMessageLink(ctx, tenantID, batchID, link)
}

// SealBatch 封存批次。
func (s *Service) SealBatch(ctx context.Context, tenantID, batchID string) (*model.SealSnapshot, error) {
	return s.batch.SealBatch(ctx, tenantID, batchID)
}

// ListSeals 列出租户封存快照。
func (s *Service) ListSeals(ctx context.Context, tenantID string, limit int) ([]*model.SealSnapshot, error) {
	return s.batch.ListSeals(ctx, tenantID, limit)
}

// ListTraces 列出批次 trace。
func (s *Service) ListTraces(ctx context.Context, tenantID, batchID string) ([]string, error) {
	return s.batch.ListTraces(ctx, tenantID, batchID)
}

// RebuildAndClassify 执行重建+分类流水线。
func (s *Service) RebuildAndClassify(ctx context.Context, tenantID, batchID string) (*RebuildSummary, error) {
	return s.rebuild.RebuildAndClassify(ctx, tenantID, batchID)
}

// ChainOfTrace 返回单条 trace 的完整视图。
func (s *Service) ChainOfTrace(ctx context.Context, tenantID, batchID, traceID string) (*TraceView, error) {
	return s.rebuild.ChainOfTrace(ctx, tenantID, batchID, traceID)
}

// AssessRisk 对批次生成可解释的链路风险评分。
func (s *Service) AssessRisk(ctx context.Context, tenantID, batchID string) (*analysis.Score, error) {
	return s.risk.AssessBatch(ctx, tenantID, batchID)
}

// ListDiagnostics 列出批次诊断。
func (s *Service) ListDiagnostics(ctx context.Context, tenantID, batchID, status string, limit, offset int) ([]*model.Diagnostic, error) {
	return s.diag.ListDiagnostics(ctx, tenantID, batchID, status, limit, offset)
}

// GetDiagnostic 读取诊断（含证据装配）。
func (s *Service) GetDiagnostic(ctx context.Context, tenantID, id string) (*model.Diagnostic, error) {
	return s.diag.GetDiagnostic(ctx, tenantID, id)
}

// ConfirmDiagnostic 确认诊断。
func (s *Service) ConfirmDiagnostic(ctx context.Context, tenantID, id, by string) (*model.Diagnostic, error) {
	return s.diag.ConfirmDiagnostic(ctx, tenantID, id, by)
}

// RejectDiagnostic 驳回诊断。
func (s *Service) RejectDiagnostic(ctx context.Context, tenantID, id, by string) (*model.Diagnostic, error) {
	return s.diag.RejectDiagnostic(ctx, tenantID, id, by)
}

// RulifyDiagnostic 规则化诊断。
func (s *Service) RulifyDiagnostic(ctx context.Context, tenantID, id, ruleName, reason string) (*model.RuleException, *model.Diagnostic, error) {
	return s.diag.RulifyDiagnostic(ctx, tenantID, id, ruleName, reason)
}

// MatchRule 测试规则匹配。
func (s *Service) MatchRule(ctx context.Context, tenantID string, bp *model.Breakpoint) (*RuleMatchResult, error) {
	return s.diag.MatchRule(ctx, tenantID, bp)
}

// RecoveryStatus 恢复状态扫描。
func (s *Service) RecoveryStatus(ctx context.Context, tenantID string) (*RecoveryStatus, error) {
	return s.recover.Status(ctx, tenantID)
}

// ResumeRecovery 恢复未完成批次。
func (s *Service) ResumeRecovery(ctx context.Context, tenantID, batchID string) (*ResumeResult, error) {
	return s.recover.Resume(ctx, tenantID, batchID)
}

// GlobalStats 全局统计。
func (s *Service) GlobalStats(ctx context.Context, tenantID string) (*GlobalStats, error) {
	return s.stats.Gather(ctx, tenantID)
}

// ListBreakpoints 列出批次断点。
func (s *Service) ListBreakpoints(ctx context.Context, batchID string, limit int) ([]*model.Breakpoint, error) {
	return s.Store.ListBreakpointsByBatch(ctx, batchID, limit)
}
