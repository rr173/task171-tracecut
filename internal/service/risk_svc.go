package service

import (
	"context"
	"fmt"

	"task171-tracecut/internal/analysis"
	"task171-tracecut/internal/model"
)

// riskService 编排批次查询、链路读取与风险评分。
type riskService struct {
	store    storeReader
	rebuild  traceReader
	analyzer *analysis.Analyzer
}

type storeReader interface {
	GetBatch(context.Context, string) (*model.Batch, error)
	ListTracesByBatch(context.Context, string) ([]string, error)
	ListDiagnosticsByTrace(context.Context, string, string) ([]*model.Diagnostic, error)
	BreakpointsOfTrace(context.Context, string, string) ([]*model.Breakpoint, error)
}

type traceReader interface {
	ChainOfTrace(context.Context, string, string, string) (*TraceView, error)
}

func newRiskService(st storeReader, reb traceReader) *riskService {
	// 使用默认权重集，保持与稳定评分契约一致：服务层不得覆盖
	// 分析器的权重，否则同一批次经 API 输出的评分、维度聚合与指纹
	// 会与分析器默认 profile 不一致。
	return &riskService{store: st, rebuild: reb, analyzer: analysis.NewAnalyzer()}
}

// AssessBatch 对批次中的全部 trace 生成风险评分。
func (r *riskService) AssessBatch(ctx context.Context, tenantID, batchID string) (*analysis.Score, error) {
	batch, err := r.store.GetBatch(ctx, batchID)
	if err != nil {
		return nil, err
	}
	if batch.TenantID != tenantID {
		return nil, model.Wrap(model.ErrCrossTenant, batchID, "batch does not belong to tenant")
	}
	traceIDs, err := r.store.ListTracesByBatch(ctx, batchID)
	if err != nil {
		return nil, fmt.Errorf("list traces for risk assessment: %w", err)
	}
	inputs := make([]analysis.TraceInput, 0, len(traceIDs))
	for _, traceID := range traceIDs {
		view, err := r.rebuild.ChainOfTrace(ctx, tenantID, batchID, traceID)
		if err != nil {
			return nil, fmt.Errorf("load trace %s for risk assessment: %w", traceID, err)
		}
		bps := view.Breakpoints
		if bps == nil {
			bps, err = r.store.BreakpointsOfTrace(ctx, batchID, traceID)
			if err != nil {
				return nil, fmt.Errorf("load breakpoints %s: %w", traceID, err)
			}
		}
		diags := view.Diagnostics
		if diags == nil {
			diags, err = r.store.ListDiagnosticsByTrace(ctx, batchID, traceID)
			if err != nil {
				return nil, fmt.Errorf("load diagnostics %s: %w", traceID, err)
			}
		}
		inputs = append(inputs, analysis.TraceInput{Chain: view.Chain, Breakpoints: bps, Diagnostics: diags})
	}
	return r.analyzer.AnalyzeBatch(batchID, inputs), nil
}
