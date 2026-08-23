package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"task171-tracecut/internal/model"
)

// UpsertSpan 幂等写入 span：相同 (batch, trace, span) 已存在时更新内容
// 与状态。调用方（ingest 层）负责在内容哈希不一致时先把旧记录标记为冲突，
// 本方法仅在语义校验通过后执行最终落盘。
func (s *Store) UpsertSpan(ctx context.Context, sp *model.Span) error {
	attrs, _ := json.Marshal(sp.Attributes)
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO spans (id, batch_id, tenant_id, trace_id, span_id, parent_span_id,
			service, operation, start_us, end_us, status_code, attributes, content_hash,
			span_status, is_root, arrival_seq, ingested_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(batch_id, trace_id, span_id) DO UPDATE SET
		   parent_span_id=excluded.parent_span_id,
		   service=excluded.service,
		   operation=excluded.operation,
		   start_us=excluded.start_us,
		   end_us=excluded.end_us,
		   status_code=excluded.status_code,
		   attributes=excluded.attributes,
		   content_hash=excluded.content_hash,
		   span_status=excluded.span_status,
		   is_root=excluded.is_root,
		   arrival_seq=excluded.arrival_seq`,
		sp.ID, sp.BatchID, sp.TenantID, sp.TraceID, sp.SpanID, sp.ParentSpanID,
		sp.Service, sp.Operation, sp.StartUs, sp.EndUs, sp.StatusCode, string(attrs),
		sp.ContentHash, string(sp.Status), boolInt(sp.IsRoot), sp.ArrivalSeq,
		sp.IngestedAt.Format(timeLayout))
	return err
}

// GetSpan 按 (batch, trace, span) 读取 span。
func (s *Store) GetSpan(ctx context.Context, batchID, traceID, spanID string) (*model.Span, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id, batch_id, tenant_id, trace_id, span_id, parent_span_id, service, operation,
			start_us, end_us, status_code, attributes, content_hash, span_status, is_root,
			arrival_seq, ingested_at
		 FROM spans WHERE batch_id=? AND trace_id=? AND span_id=?`,
		batchID, traceID, spanID)
	return scanSpan(row)
}

// GetSpanByInternalID 按内部主键读取 span。
func (s *Store) GetSpanByInternalID(ctx context.Context, id string) (*model.Span, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id, batch_id, tenant_id, trace_id, span_id, parent_span_id, service, operation,
			start_us, end_us, status_code, attributes, content_hash, span_status, is_root,
			arrival_seq, ingested_at
		 FROM spans WHERE id=?`, id)
	return scanSpan(row)
}

// ListSpansByTrace 列出某批次某 trace 的全部 span（按到达序号排序）。
func (s *Store) ListSpansByTrace(ctx context.Context, batchID, traceID string) ([]*model.Span, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, batch_id, tenant_id, trace_id, span_id, parent_span_id, service, operation,
			start_us, end_us, status_code, attributes, content_hash, span_status, is_root,
			arrival_seq, ingested_at
		 FROM spans WHERE batch_id=? AND trace_id=? ORDER BY arrival_seq ASC`,
		batchID, traceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanSpans(rows)
}

// ListTracesByBatch 列出批次内去重后的 trace 集合。
func (s *Store) ListTracesByBatch(ctx context.Context, batchID string) ([]string, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT DISTINCT trace_id FROM spans WHERE batch_id=? ORDER BY trace_id`, batchID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]string, 0)
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// CountSpansByTrace 统计某 trace 的 span 数。
func (s *Store) CountSpansByTrace(ctx context.Context, batchID, traceID string) (int, error) {
	return scanRowCount(s.db.QueryRowContext(ctx,
		`SELECT COUNT(1) FROM spans WHERE batch_id=? AND trace_id=?`, batchID, traceID))
}

// MaxArrivalSeq 返回批次内最大到达序号（用于游标恢复）。
func (s *Store) MaxArrivalSeq(ctx context.Context, batchID, traceID string) (int64, error) {
	var v int64
	err := s.db.QueryRowContext(ctx,
		`SELECT COALESCE(MAX(arrival_seq), 0) FROM spans WHERE batch_id=? AND trace_id=?`,
		batchID, traceID).Scan(&v)
	return v, err
}

// SetSpanStatus 批量更新 span 分类状态。
func (s *Store) SetSpanStatus(ctx context.Context, batchID, traceID, spanID string, status model.SpanStatus) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE spans SET span_status=? WHERE batch_id=? AND trace_id=? AND span_id=?`,
		string(status), batchID, traceID, spanID)
	return err
}

// CountSpans 统计批次内 span 总数。
func (s *Store) CountSpans(ctx context.Context, batchID string) (int, error) {
	return scanRowCount(s.db.QueryRowContext(ctx,
		`SELECT COUNT(1) FROM spans WHERE batch_id=?`, batchID))
}

// SpanContentHashes 返回批次内全部 span 的内容哈希（用于封存快照）。
func (s *Store) SpanContentHashes(ctx context.Context, batchID string) ([]string, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT content_hash FROM spans WHERE batch_id=? ORDER BY arrival_seq ASC`, batchID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]string, 0)
	for rows.Next() {
		var h string
		if err := rows.Scan(&h); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// scanSpan 解析一行 span。
func scanSpan(r rowScanner) (*model.Span, error) {
	var (
		sp        model.Span
		status, at string
		attrsJSON string
		root      int
	)
	err := r.Scan(&sp.ID, &sp.BatchID, &sp.TenantID, &sp.TraceID, &sp.SpanID, &sp.ParentSpanID,
		&sp.Service, &sp.Operation, &sp.StartUs, &sp.EndUs, &sp.StatusCode, &attrsJSON,
		&sp.ContentHash, &status, &root, &sp.ArrivalSeq, &at)
	if err == sql.ErrNoRows {
		return nil, model.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("scan span: %w", err)
	}
	sp.Status = model.SpanStatus(status)
	sp.IsRoot = root != 0
	sp.IngestedAt = parseTime(at)
	_ = json.Unmarshal([]byte(attrsJSON), &sp.Attributes)
	if sp.Attributes == nil {
		sp.Attributes = []model.KVPair{}
	}
	return &sp, nil
}

// scanSpans 解析多行 span。
func scanSpans(rows *sql.Rows) ([]*model.Span, error) {
	out := make([]*model.Span, 0)
	for rows.Next() {
		sp, err := scanSpan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, sp)
	}
	return out, rows.Err()
}

// boolInt 把布尔值转为 SQLite INTEGER。
func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
