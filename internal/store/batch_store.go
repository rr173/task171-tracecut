package store

import (
	"context"
	"database/sql"
	"fmt"

	"task171-tracecut/internal/model"
)

// CreateBatch 持久化新批次。
func (s *Store) CreateBatch(ctx context.Context, b *model.Batch) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO batches (id, tenant_id, name, status, description, span_count, trace_count,
			conflict_count, breakpoint_count, policy_snapshot_hash, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		b.ID, b.TenantID, b.Name, string(b.Status), b.Description, b.SpanCount, b.TraceCount,
		b.ConflictCount, b.BreakpointCount, b.PolicySnapshotHash,
		b.CreatedAt.Format(timeLayout), b.UpdatedAt.Format(timeLayout))
	return err
}

// GetBatch 按 ID 读取批次。
func (s *Store) GetBatch(ctx context.Context, id string) (*model.Batch, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id, tenant_id, name, status, description, span_count, trace_count,
			conflict_count, breakpoint_count, policy_snapshot_hash, created_at, updated_at
		 FROM batches WHERE id = ?`, id)
	return scanBatch(row)
}

// ListBatches 按租户列出批次（按创建时间倒序）。
func (s *Store) ListBatches(ctx context.Context, tenantID string, limit, offset int) ([]*model.Batch, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, tenant_id, name, status, description, span_count, trace_count,
			conflict_count, breakpoint_count, policy_snapshot_hash, created_at, updated_at
		 FROM batches WHERE tenant_id = ? ORDER BY created_at DESC LIMIT ? OFFSET ?`,
		tenantID, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]*model.Batch, 0)
	for rows.Next() {
		b, err := scanBatch(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// UpdateBatch 更新批次状态与统计字段。
func (s *Store) UpdateBatch(ctx context.Context, b *model.Batch) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE batches SET status=?, span_count=?, trace_count=?, conflict_count=?,
			breakpoint_count=?, policy_snapshot_hash=?, updated_at=?
		 WHERE id=?`,
		string(b.Status), b.SpanCount, b.TraceCount, b.ConflictCount, b.BreakpointCount,
		b.PolicySnapshotHash, b.UpdatedAt.Format(timeLayout), b.ID)
	return err
}

// CountBatch 统计某个批次。
func (s *Store) CountBatch(ctx context.Context, id string) (int, error) {
	return scanRowCount(s.db.QueryRowContext(ctx, `SELECT COUNT(1) FROM batches WHERE id=?`, id))
}

// scanBatch 从扫描行解析批次。
type rowScanner interface {
	Scan(dest ...any) error
}

func scanBatch(r rowScanner) (*model.Batch, error) {
	var (
		b               model.Batch
		status, created, updated string
	)
	err := r.Scan(&b.ID, &b.TenantID, &b.Name, &status, &b.Description, &b.SpanCount,
		&b.TraceCount, &b.ConflictCount, &b.BreakpointCount, &b.PolicySnapshotHash,
		&created, &updated)
	if err == sql.ErrNoRows {
		return nil, model.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("scan batch: %w", err)
	}
	b.Status = model.BatchStatus(status)
	b.CreatedAt = parseTime(created)
	b.UpdatedAt = parseTime(updated)
	return &b, nil
}
