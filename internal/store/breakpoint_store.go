package store

import (
	"context"
	"database/sql"
	"fmt"

	"task171-tracecut/internal/model"
)

// ReplaceBreakpoints 以事务方式重写某 trace 的断点集合（先删后插），
// 保证重建幂等：重复重建不会累积重复断点。
func (s *Store) ReplaceBreakpoints(ctx context.Context, batchID, traceID string, bps []*model.Breakpoint) error {
	return s.WithTx(ctx, func(tx *Tx) error {
		if _, err := tx.ExecContext(ctx,
			`DELETE FROM breakpoints WHERE batch_id=? AND trace_id=?`, batchID, traceID); err != nil {
			return err
		}
		for _, bp := range bps {
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO breakpoints (id, batch_id, trace_id, kind, span_id, parent_id,
					service, operation, detail, expectation, evidence_ref, created_at)
				 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				bp.ID, bp.BatchID, bp.TraceID, string(bp.Kind), bp.SpanID, bp.ParentID,
				bp.Service, bp.Operation, bp.Detail, bp.Expectation, bp.EvidenceRef,
				bp.CreatedAt.Format(timeLayout)); err != nil {
				return err
			}
		}
		return nil
	})
}

// BreakpointsOfTrace 列出某 trace 的断点。
func (s *Store) BreakpointsOfTrace(ctx context.Context, batchID, traceID string) ([]*model.Breakpoint, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, batch_id, trace_id, kind, span_id, parent_id, service, operation,
			detail, expectation, evidence_ref, created_at
		 FROM breakpoints WHERE batch_id=? AND trace_id=? ORDER BY created_at ASC`,
		batchID, traceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanBreakpoints(rows)
}

// ListBreakpointsByBatch 列出批次的全部断点（按类型分组排序）。
func (s *Store) ListBreakpointsByBatch(ctx context.Context, batchID string, limit int) ([]*model.Breakpoint, error) {
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, batch_id, trace_id, kind, span_id, parent_id, service, operation,
			detail, expectation, evidence_ref, created_at
		 FROM breakpoints WHERE batch_id=? ORDER BY kind ASC, created_at ASC LIMIT ?`,
		batchID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanBreakpoints(rows)
}

// CountBreakpoints 统计批次断点总数。
func (s *Store) CountBreakpoints(ctx context.Context, batchID string) (int, error) {
	return scanRowCount(s.db.QueryRowContext(ctx,
		`SELECT COUNT(1) FROM breakpoints WHERE batch_id=?`, batchID))
}

func scanBreakpoints(rows *sql.Rows) ([]*model.Breakpoint, error) {
	out := make([]*model.Breakpoint, 0)
	for rows.Next() {
		var (
			bp              model.Breakpoint
			kind, createdAt string
		)
		if err := rows.Scan(&bp.ID, &bp.BatchID, &bp.TraceID, &kind, &bp.SpanID, &bp.ParentID,
			&bp.Service, &bp.Operation, &bp.Detail, &bp.Expectation, &bp.EvidenceRef,
			&createdAt); err != nil {
			return nil, fmt.Errorf("scan breakpoint: %w", err)
		}
		bp.Kind = model.BreakpointKind(kind)
		bp.CreatedAt = parseTime(createdAt)
		out = append(out, &bp)
	}
	return out, rows.Err()
}
