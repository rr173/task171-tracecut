package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"task171-tracecut/internal/model"
)

// Tx 包装数据库事务，为业务层提供事务内的持久化操作。
// 事务方法必须通过 Store.WithTx 获取，不可直接构造。
type Tx struct {
	*sql.Tx
}

// UpsertSpan 在事务内幂等写入 span。
func (t *Tx) UpsertSpan(ctx context.Context, sp *model.Span) error {
	attrs, _ := json.Marshal(sp.Attributes)
	_, err := t.ExecContext(ctx,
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

// TouchBatchStats 重算批次统计（span 数、trace 数、冲突数）并更新时间戳。
// 应在同一事务内批量写入 span 后调用，保证统计与数据一致。
func (t *Tx) TouchBatchStats(ctx context.Context, batchID string) error {
	var spanCount, conflictCount int
	if err := t.QueryRowContext(ctx,
		`SELECT COUNT(1), COALESCE(SUM(CASE WHEN span_status='conflict' THEN 1 ELSE 0 END), 0)
		 FROM spans WHERE batch_id=?`, batchID).Scan(&spanCount, &conflictCount); err != nil {
		return fmt.Errorf("count spans in tx: %w", err)
	}
	var traceCount int
	if err := t.QueryRowContext(ctx,
		`SELECT COUNT(DISTINCT trace_id) FROM spans WHERE batch_id=?`, batchID).Scan(&traceCount); err != nil {
		return fmt.Errorf("count traces in tx: %w", err)
	}
	_, err := t.ExecContext(ctx,
		`UPDATE batches SET span_count=?, trace_count=?, conflict_count=?, updated_at=?
		 WHERE id=?`,
		spanCount, traceCount, conflictCount, nowISO(), batchID)
	return err
}
