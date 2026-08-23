package service

import (
	"context"
	"fmt"

	"task171-tracecut/internal/model"
	"task171-tracecut/internal/rebuild"
	"task171-tracecut/internal/store"
)

// rebuildService 编排因果链重建 → 断点分类 → 规则自动归类 → 批次状态推进。
type rebuildService struct {
	store *store.Store
	svc   *Service
}

func newRebuildService(st *store.Store, svc *Service) *rebuildService {
	return &rebuildService{store: st, svc: svc}
}

// RebuildAndClassify 对批次执行完整重建流水线：
//  1. 重建全部 trace 的因果链（rebuild 模块）；
//  2. 对每条链的断点生成候选诊断（diagnose 模块）；
//  3. 尝试规则自动归类（rules 模块）：命中规则且开启自动归类 →
//     诊断直接置为已确认并关联规则；
//  4. 批次推进到可重建/已诊断状态。
func (r *rebuildService) RebuildAndClassify(ctx context.Context, tenantID, batchID string) (*RebuildSummary, error) {
	batch, err := r.store.GetBatch(ctx, batchID)
	if err != nil {
		return nil, err
	}
	if batch.TenantID != tenantID {
		return nil, model.Wrap(model.ErrCrossTenant, batchID, "batch does not belong to tenant")
	}
	chains, err := r.svc.Rebuild.RebuildBatch(ctx, batch)
	if err != nil {
		return nil, fmt.Errorf("rebuild batch: %w", err)
	}

	summary := &RebuildSummary{BatchID: batchID, TraceCount: len(chains)}
	for _, ch := range chains {
		summary.TotalBreakpoints += len(ch.Breakpoints)
		if ch.Status == model.ChainTruncated {
			summary.Truncated++
		} else if ch.Status == model.ChainCyclic {
			summary.Cyclic++
		} else if ch.Status == model.ChainContinuous {
			summary.Continuous++
		}

		// 生成候选诊断。
		created, err := r.svc.Diagnose.ClassifyTrace(ctx, batch, ch.TraceID, ch.Breakpoints)
		if err != nil {
			return nil, fmt.Errorf("classify trace %s: %w", ch.TraceID, err)
		}
		summary.CreatedDiagnostics += len(created)

		// 规则自动归类：命中规则 → 直接确认并规则化。
		for _, d := range created {
			bp := breakpointFromDiagnostic(d)
			rule, err := r.svc.Rules.MatchAutoClassify(ctx, tenantID, bp)
			if err != nil {
				return nil, err
			}
			if rule == nil || !rule.AutoClassify {
				continue
			}
			if _, err := r.svc.Diagnose.Confirm(ctx, d.ID, "rule-engine"); err != nil {
				return nil, err
			}
			if err := d.Rulify(rule.ID); err != nil {
				return nil, err
			}
			if err := r.store.UpdateDiagnostic(ctx, d); err != nil {
				return nil, err
			}
			summary.AutoClassified++
		}
	}

	// 推进批次状态。
	if summary.CreatedDiagnostics > 0 || summary.TotalBreakpoints > 0 {
		if err := batch.MarkDiagnosed(); err != nil {
			return nil, err
		}
	} else {
		if err := batch.MarkRebuildable(); err != nil {
			return nil, err
		}
	}
	batch.BreakpointCount = summary.TotalBreakpoints
	if err := r.store.UpdateBatch(ctx, batch); err != nil {
		return nil, err
	}
	return summary, nil
}

// ChainOfTrace 返回单条 trace 的链路图（节点+边+断点+诊断），
// 供 HTTP 层展示链路详情。若批次已封存则叠加封存快照信息。
func (r *rebuildService) ChainOfTrace(ctx context.Context, tenantID, batchID, traceID string) (*TraceView, error) {
	batch, err := r.store.GetBatch(ctx, batchID)
	if err != nil {
		return nil, err
	}
	if batch.TenantID != tenantID {
		return nil, model.Wrap(model.ErrCrossTenant, batchID, "batch does not belong to tenant")
	}
	spans, err := r.store.ListSpansByTrace(ctx, batchID, traceID)
	if err != nil {
		return nil, err
	}
	if len(spans) == 0 {
		return nil, model.ErrNotFound
	}
	// 组装链路图。
	links := r.store.QueryConsumedByTrace(ctx, batchID, traceID)
	chain := rebuild.BuildChainGraph(batchID, tenantID, traceID, spans, links)

	// 关联断点与诊断。
	breakpoints, err := r.store.BreakpointsOfTrace(ctx, batchID, traceID)
	if err != nil {
		return nil, err
	}
	diagnostics, err := r.store.ListDiagnosticsByTrace(ctx, batchID, traceID)
	if err != nil {
		return nil, err
	}
	view := &TraceView{
		Chain:        chain,
		Breakpoints:  breakpoints,
		Diagnostics:  diagnostics,
		Sealed:       batch.Status == model.BatchSealed,
	}
	return view, nil
}

// TraceView 描述一条 trace 的完整视图。
type TraceView struct {
	Chain       *model.Chain          `json:"chain"`
	Breakpoints []*model.Breakpoint   `json:"breakpoints"`
	Diagnostics []*model.Diagnostic   `json:"diagnostics"`
	Sealed      bool                  `json:"sealed"`
}

// RebuildSummary 描述一次重建流水线的结果。
type RebuildSummary struct {
	BatchID            string `json:"batch_id"`
	TraceCount         int    `json:"trace_count"`
	TotalBreakpoints   int    `json:"total_breakpoints"`
	Continuous         int    `json:"continuous"`
	Truncated          int    `json:"truncated"`
	Cyclic             int    `json:"cyclic"`
	CreatedDiagnostics int    `json:"created_diagnostics"`
	AutoClassified     int    `json:"auto_classified"`
}

// breakpointFromDiagnostic 从诊断反构断点（供规则匹配）。
func breakpointFromDiagnostic(d *model.Diagnostic) *model.Breakpoint {
	return &model.Breakpoint{
		BatchID:   d.BatchID,
		TraceID:   d.TraceID,
		Kind:      d.Kind,
		SpanID:    d.SpanID,
		ParentID:  d.ParentID,
		Service:   d.Service,
		Operation: d.Operation,
	}
}
