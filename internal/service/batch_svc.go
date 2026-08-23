package service

import (
	"context"
	"fmt"

	"task171-tracecut/internal/ingest"
	"task171-tracecut/internal/model"
	"task171-tracecut/internal/store"
)

// batchService 封装追踪批次的创建、查询、追加与封存编排。
type batchService struct {
	store  *store.Store
	ingest *ingest.Service
}

func newBatchService(st *store.Store, ing *ingest.Service) *batchService {
	return &batchService{store: st, ingest: ing}
}

// CreateBatch 创建追踪批次（接收中状态）。
func (b *batchService) CreateBatch(ctx context.Context, tenantID, name, description string) (*model.Batch, error) {
	if tenantID == "" || name == "" {
		return nil, model.Wrap(model.ErrInvalidInput, "", "tenant_id and name are required")
	}
	batch := model.NewBatch(tenantID, name, description)
	if err := b.store.CreateBatch(ctx, batch); err != nil {
		return nil, fmt.Errorf("create batch: %w", err)
	}
	return batch, nil
}

// GetBatch 读取批次，校验租户归属。
func (b *batchService) GetBatch(ctx context.Context, tenantID, batchID string) (*model.Batch, error) {
	batch, err := b.store.GetBatch(ctx, batchID)
	if err != nil {
		return nil, err
	}
	if batch.TenantID != tenantID {
		return nil, model.Wrap(model.ErrCrossTenant, batchID, "batch does not belong to tenant")
	}
	return batch, nil
}

// ListBatches 分页列出租户批次。
func (b *batchService) ListBatches(ctx context.Context, tenantID string, limit, offset int) ([]*model.Batch, error) {
	return b.store.ListBatches(ctx, tenantID, limit, offset)
}

// IngestSpans 向批次追加 span（摄取模块）。
func (b *batchService) IngestSpans(ctx context.Context, tenantID, batchID string,
	inputs []*model.SpanInput) (*ingest.IngestResult, error) {
	batch, err := b.GetBatch(ctx, tenantID, batchID)
	if err != nil {
		return nil, err
	}
	return b.ingest.IngestBatch(ctx, batch, inputs)
}

// RegisterMessageLink 登记消息传播关联。
func (b *batchService) RegisterMessageLink(ctx context.Context, tenantID, batchID string,
	link *model.MessageLink) error {
	batch, err := b.GetBatch(ctx, tenantID, batchID)
	if err != nil {
		return err
	}
	link.BatchID = batchID
	link.TenantID = tenantID
	return b.ingest.RegisterMessageLink(ctx, batch, link)
}

// SealBatch 封存批次：冻结 span 哈希与当时策略快照。
func (b *batchService) SealBatch(ctx context.Context, tenantID, batchID string) (*model.SealSnapshot, error) {
	batch, err := b.GetBatch(ctx, tenantID, batchID)
	if err != nil {
		return nil, err
	}
	if err := batch.Seal(); err != nil {
		return nil, err
	}
	// 收集原始 span 哈希。
	hashes, err := b.store.SpanContentHashes(ctx, batchID)
	if err != nil {
		return nil, err
	}
	// 收集当前生效策略快照。
	policies, err := b.store.ListPolicies(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	active := make([]*model.SamplingPolicy, 0)
	for _, p := range policies {
		if p.Active {
			active = append(active, p)
		}
	}
	// 收集批次内诊断。
	diags, err := b.store.ListDiagnostics(ctx, batchID, "", 1000, 0)
	if err != nil {
		return nil, err
	}
	snap := model.NewSealSnapshot(batchID, tenantID, len(hashes), hashes, active, diags,
		batch.BreakpointCount)
	if err := b.store.CreateSealSnapshot(ctx, snap); err != nil {
		return nil, err
	}
	if err := b.store.UpdateBatch(ctx, batch); err != nil {
		return nil, err
	}
	return snap, nil
}

// ListSeals 列出租户封存快照。
func (b *batchService) ListSeals(ctx context.Context, tenantID string, limit int) ([]*model.SealSnapshot, error) {
	return b.store.ListSealSnapshots(ctx, tenantID, limit)
}

// ListTraces 列出批次内 trace ID 列表。
func (b *batchService) ListTraces(ctx context.Context, tenantID, batchID string) ([]string, error) {
	if _, err := b.GetBatch(ctx, tenantID, batchID); err != nil {
		return nil, err
	}
	return b.store.ListTracesByBatch(ctx, batchID)
}
