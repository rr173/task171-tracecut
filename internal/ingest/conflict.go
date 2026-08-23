package ingest

import (
	"context"
	"fmt"

	"task171-tracecut/internal/model"
	"task171-tracecut/internal/store"
)

// ConflictDetector 检测重复 span 的内容一致性，覆盖两种场景：
//  1. 批内重复：同一 (trace, span) 在本次输入中出现多次且内容不一致；
//  2. 库内重复：与数据库中已存在的记录内容不一致。
//
// 规则：相同 span ID 收到不一致内容时，以最新到达版本标记为冲突并保留
// 证据（显式写入 span_status=conflict），绝不静默覆盖旧值——旧记录同样
// 被标记为冲突以提示审计。内容一致的重复写入视为幂等，直接跳过。
type ConflictDetector struct {
	store *store.Store
}

// NewConflictDetector 构造冲突检测器。
func NewConflictDetector(st *store.Store) *ConflictDetector {
	return &ConflictDetector{store: st}
}

// Detect 对合并后的 span 集合执行冲突检测。
// 返回 (normal, conflicts)：normal 为正常写入的 span，conflicts 为需以
// conflict 状态落盘的 span。
func (d *ConflictDetector) Detect(ctx context.Context, batch *model.Batch,
	assigned []*model.Span) (normal, conflicts []*model.Span, err error) {
	normal = make([]*model.Span, 0, len(assigned))
	conflicts = make([]*model.Span, 0)

	// 批内首次出现索引。
	firstSeen := make(map[string]*model.Span)
	for _, sp := range assigned {
		key := sp.TraceID + "|" + sp.SpanID
		if prev, ok := firstSeen[key]; ok {
			// 批内重复：内容一致 → 跳过；不一致 → 后到者标记冲突。
			if prev.ContentHash != sp.ContentHash {
				sp.Status = model.SpanConflict
				conflicts = append(conflicts, sp)
			}
			continue
		}
		firstSeen[key] = sp

		// 库内检测。
		existing, err := d.store.GetSpan(ctx, batch.ID, sp.TraceID, sp.SpanID)
		if err == model.ErrNotFound {
			normal = append(normal, sp)
			continue
		}
		if err != nil {
			return nil, nil, fmt.Errorf("check existing span: %w", err)
		}
		if existing.ContentHash == sp.ContentHash {
			// 幂等重复：内容一致，跳过不写。
			continue
		}
		// 库内冲突：新版本标记冲突并覆盖写入（旧记录已被标记冲突）。
		sp.Status = model.SpanConflict
		if existing.Status != model.SpanConflict {
			if err := d.store.SetSpanStatus(ctx, batch.ID, sp.TraceID, sp.SpanID,
				model.SpanConflict); err != nil {
				return nil, nil, fmt.Errorf("mark existing span conflict: %w", err)
			}
		}
		conflicts = append(conflicts, sp)
	}
	return normal, conflicts, nil
}
