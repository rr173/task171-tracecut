// Package ingest 实现 span 摄取模块：接收流式 span 与消息关联写入，
// 负责基础校验、乱序稳定合并与内容冲突检测。
// 同一 trace 的片段乱序到达时，按 span ID 收敛到唯一记录并以到达序号
// 排序；相同 span ID 收到不一致内容时标记冲突并保留证据，绝不静默覆盖。
package ingest

import (
	"context"
	"fmt"
	"sync"

	"task171-tracecut/internal/model"
	"task171-tracecut/internal/store"
)

// Service 是摄取模块的入口，聚合校验器、冲突检测器与合并器。
type Service struct {
	store     *store.Store
	validator *Validator
	conflicts *ConflictDetector
	merger    *Merger

	// seqMu 保护到达序号分配（并发写入时保证单调）。
	seqMu sync.Mutex
	seq   int64
}

// NewService 构造摄取服务。
func NewService(st *store.Store) *Service {
	return &Service{
		store:     st,
		validator: NewValidator(),
		conflicts: NewConflictDetector(st),
		merger:    NewMerger(),
	}
}

// IngestBatch 校验并落盘一批 span。
// 返回：写入成功的 span 数、冲突标记数、错误。
// 任一条 span 校验失败都会整体拒绝（原子性由调用方事务保证）。
func (s *Service) IngestBatch(ctx context.Context, batch *model.Batch, spans []*model.SpanInput) (*IngestResult, error) {
	if batch == nil {
		return nil, fmt.Errorf("batch is nil")
	}
	if !batch.AppendAllowed() {
		return nil, model.Wrap(model.ErrSealedAppend, batch.ID,
			fmt.Sprintf("batch status=%s does not allow append", batch.Status))
	}
	if len(spans) == 0 {
		return &IngestResult{}, nil
	}
	for _, in := range spans {
		if in == nil {
			return nil, model.Wrap(model.ErrInvalidInput, "", "nil span input")
		}
		if err := s.validator.Validate(in); err != nil {
			return nil, err
		}
	}

	// 分配稳定到达序号并按 trace 归并（乱序收敛）。
	assigned := s.merger.Merge(batch, spans, s.nextSeq())

	// 冲突检测：批内重复 + 库内重复，内容不一致标记冲突保留证据。
	normal, conflictSpans, err := s.conflicts.Detect(ctx, batch, assigned)
	if err != nil {
		return nil, fmt.Errorf("conflict detect: %w", err)
	}

	// 落盘：冲突记录以 conflict 状态写入，其余正常写入。
	err = s.store.WithTx(ctx, func(tx *store.Tx) error { return s.persist(ctx, tx, batch, normal, conflictSpans) })
	if err != nil {
		return nil, fmt.Errorf("persist spans: %w", err)
	}
	return &IngestResult{
		Inserted:      len(normal) + len(conflictSpans),
		Conflicts:     len(conflictSpans),
		ConflictSpans: conflictSpans,
	}, nil
}

// RegisterMessageLink 校验并持久化一条消息传播关联。
func (s *Service) RegisterMessageLink(ctx context.Context, batch *model.Batch, m *model.MessageLink) error {
	if batch == nil {
		return fmt.Errorf("batch is nil")
	}
	if !batch.AppendAllowed() {
		return model.Wrap(model.ErrSealedAppend, batch.ID, "sealed batch cannot accept message links")
	}
	if m.TenantID != batch.TenantID {
		return model.Wrap(model.ErrCrossTenant, m.ID, "message link tenant mismatch")
	}
	if err := m.Validate(); err != nil {
		return err
	}
	return s.store.CreateMessageLink(ctx, m)
}

// persist 在事务中写入正常 span 与冲突标记 span。
func (s *Service) persist(ctx context.Context, tx *store.Tx, batch *model.Batch, normal, conflicts []*model.Span) error {
	for _, sp := range normal {
		if err := tx.UpsertSpan(ctx, sp); err != nil {
			return err
		}
	}
	for _, sp := range conflicts {
		if err := tx.UpsertSpan(ctx, sp); err != nil {
			return err
		}
	}
	// 更新批次统计。
	if len(normal)+len(conflicts) > 0 {
		if err := tx.TouchBatchStats(ctx, batch.ID); err != nil {
			return err
		}
	}
	return nil
}

// nextSeq 分配单调递增的到达序号。
func (s *Service) nextSeq() int64 {
	s.seqMu.Lock()
	defer s.seqMu.Unlock()
	s.seq++
	return s.seq
}

// IngestResult 描述一次摄取的结果。
type IngestResult struct {
	Inserted      int           `json:"inserted"`
	Conflicts     int           `json:"conflicts"`
	ConflictSpans []*model.Span `json:"conflict_spans,omitempty"`
}
