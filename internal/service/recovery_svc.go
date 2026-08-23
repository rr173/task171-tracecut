package service

import (
	"context"
	"fmt"
	"time"

	"task171-tracecut/internal/model"
	"task171-tracecut/internal/rebuild"
	"task171-tracecut/internal/store"
)

// recoveryService 实现重启恢复：扫描未完成批次与重建游标，
// 从未完成处继续重建，保证崩溃后数据不丢失、进度可续。
type recoveryService struct {
	store   *store.Store
	rebuild *rebuild.Service
}

func newRecoveryService(st *store.Store, reb *rebuild.Service) *recoveryService {
	return &recoveryService{store: st, rebuild: reb}
}

// RecoveryStatus 描述恢复扫描结果。
type RecoveryStatus struct {
	CheckedBatches    int                 `json:"checked_batches"`
	IncompleteBatches []IncompleteBatch   `json:"incomplete_batches"`
	IncompleteTraces  int                 `json:"incomplete_traces"`
	ScannedAt         time.Time           `json:"scanned_at"`
}

// IncompleteBatch 描述一个未完成批次。
type IncompleteBatch struct {
	BatchID           string `json:"batch_id"`
	Name              string `json:"name"`
	Status            string `json:"status"`
	SpanCount         int    `json:"span_count"`
	TraceCount        int    `json:"trace_count"`
	IncompleteTraces  int    `json:"incomplete_traces"`
}

// Status 扫描全部批次，汇总未完成批次与未完成 trace 游标。
func (r *recoveryService) Status(ctx context.Context, tenantID string) (*RecoveryStatus, error) {
	batches, err := r.store.ListBatches(ctx, tenantID, 500, 0)
	if err != nil {
		return nil, err
	}
	st := &RecoveryStatus{ScannedAt: time.Now().UTC()}
	for _, b := range batches {
		if b.Status == model.BatchSealed {
			continue
		}
		st.CheckedBatches++
		incomplete, err := r.store.CountIncompleteCursors(ctx, b.ID)
		if err != nil {
			return nil, err
		}
		if incomplete > 0 {
			st.IncompleteTraces += incomplete
			st.IncompleteBatches = append(st.IncompleteBatches, IncompleteBatch{
				BatchID: b.ID, Name: b.Name, Status: string(b.Status),
				SpanCount: b.SpanCount, TraceCount: b.TraceCount,
				IncompleteTraces: incomplete,
			})
		}
	}
	return st, nil
}

// Resume 对指定批次恢复未完成的 trace 重建。
// batchID 为空时恢复租户全部未完成批次。
func (r *recoveryService) Resume(ctx context.Context, tenantID, batchID string) (*ResumeResult, error) {
	var batches []*model.Batch
	if batchID != "" {
		b, err := r.store.GetBatch(ctx, batchID)
		if err != nil {
			return nil, err
		}
		if b.TenantID != tenantID {
			return nil, model.Wrap(model.ErrCrossTenant, batchID, "batch does not belong to tenant")
		}
		batches = []*model.Batch{b}
	} else {
		all, err := r.store.ListBatches(ctx, tenantID, 500, 0)
		if err != nil {
			return nil, err
		}
		for _, b := range all {
			if b.Status != model.BatchSealed {
				batches = append(batches, b)
			}
		}
	}
	res := &ResumeResult{TenantID: tenantID}
	for _, b := range batches {
		incomplete, err := r.store.ListIncompleteCursors(ctx, b.ID)
		if err != nil {
			return nil, err
		}
		if len(incomplete) == 0 {
			continue
		}
		res.BatchesResumed++
		for _, c := range incomplete {
			if c.Phase == model.PhaseDone {
				continue
			}
			chain, err := r.rebuild.RebuildTrace(ctx, b, c.TraceID)
			if err != nil {
				return nil, fmt.Errorf("resume trace %s in batch %s: %w", c.TraceID, b.ID, err)
			}
			res.TracesResumed++
			res.BreakpointsFound += len(chain.Breakpoints)
		}
	}
	return res, nil
}

// ResumeResult 描述一次恢复的结果。
type ResumeResult struct {
	TenantID        string `json:"tenant_id"`
	BatchesResumed  int    `json:"batches_resumed"`
	TracesResumed   int    `json:"traces_resumed"`
	BreakpointsFound int   `json:"breakpoints_found"`
}
