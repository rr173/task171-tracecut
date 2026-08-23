package store

import (
	"context"
	"database/sql"
	"fmt"

	"task171-tracecut/internal/model"
)

// UpsertCursor 持久化重建游标（按 batch+trace 幂等）。
func (s *Store) UpsertCursor(ctx context.Context, c *model.RebuildCursor) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO rebuild_cursors (batch_id, trace_id, phase, last_arrival, span_count,
			chain_status, breakpoints, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(batch_id, trace_id) DO UPDATE SET
		   phase=excluded.phase,
		   last_arrival=excluded.last_arrival,
		   span_count=excluded.span_count,
		   chain_status=excluded.chain_status,
		   breakpoints=excluded.breakpoints,
		   updated_at=excluded.updated_at`,
		c.BatchID, c.TraceID, string(c.Phase), c.LastArrival, c.SpanCount,
		string(c.ChainStatus), c.Breakpoints, c.UpdatedAt.Format(timeLayout))
	return err
}

// GetCursor 读取重建游标。
func (s *Store) GetCursor(ctx context.Context, batchID, traceID string) (*model.RebuildCursor, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT batch_id, trace_id, phase, last_arrival, span_count, chain_status, breakpoints, updated_at
		 FROM rebuild_cursors WHERE batch_id=? AND trace_id=?`, batchID, traceID)
	return scanCursor(row)
}

// ListIncompleteCursors 列出批次内未完成（非 done）的游标，供重启恢复。
func (s *Store) ListIncompleteCursors(ctx context.Context, batchID string) ([]*model.RebuildCursor, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT batch_id, trace_id, phase, last_arrival, span_count, chain_status, breakpoints, updated_at
		 FROM rebuild_cursors WHERE batch_id=? AND phase != 'done' ORDER BY updated_at`,
		batchID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]*model.RebuildCursor, 0)
	for rows.Next() {
		c, err := scanCursor(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// CountCursors 统计批次内 trace 游标数。
func (s *Store) CountCursors(ctx context.Context, batchID string) (int, error) {
	return scanRowCount(s.db.QueryRowContext(ctx,
		`SELECT COUNT(1) FROM rebuild_cursors WHERE batch_id=?`, batchID))
}

// CountIncompleteCursors 统计批次内未完成游标数。
func (s *Store) CountIncompleteCursors(ctx context.Context, batchID string) (int, error) {
	return scanRowCount(s.db.QueryRowContext(ctx,
		`SELECT COUNT(1) FROM rebuild_cursors WHERE batch_id=? AND phase != 'done'`, batchID))
}

func scanCursor(r rowScanner) (*model.RebuildCursor, error) {
	var (
		c                model.RebuildCursor
		phase, chainStat string
		updated          string
	)
	err := r.Scan(&c.BatchID, &c.TraceID, &phase, &c.LastArrival, &c.SpanCount,
		&chainStat, &c.Breakpoints, &updated)
	if err == sql.ErrNoRows {
		return nil, model.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("scan cursor: %w", err)
	}
	c.Phase = model.RebuildPhase(phase)
	c.ChainStatus = model.ChainStatus(chainStat)
	c.UpdatedAt = parseTime(updated)
	return &c, nil
}
