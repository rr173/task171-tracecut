package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"task171-tracecut/internal/model"
)

// CreatePolicy 持久化采样策略。
func (s *Store) CreatePolicy(ctx context.Context, p *model.SamplingPolicy) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO policies (id, tenant_id, name, service_pattern, operation_pattern,
			sample_rate, keep_error, priority, active, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		p.ID, p.TenantID, p.Name, p.ServicePattern, p.OperationPattern,
		p.SampleRate, boolInt(p.KeepError), p.Priority, boolInt(p.Active),
		p.CreatedAt.Format(timeLayout), p.UpdatedAt.Format(timeLayout))
	return err
}

// GetPolicy 读取策略。
func (s *Store) GetPolicy(ctx context.Context, id string) (*model.SamplingPolicy, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id, tenant_id, name, service_pattern, operation_pattern, sample_rate,
			keep_error, priority, active, created_at, updated_at
		 FROM policies WHERE id=?`, id)
	return scanPolicy(row)
}

// ListPolicies 列出租户的全部策略（按优先级降序）。
func (s *Store) ListPolicies(ctx context.Context, tenantID string) ([]*model.SamplingPolicy, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, tenant_id, name, service_pattern, operation_pattern, sample_rate,
			keep_error, priority, active, created_at, updated_at
		 FROM policies WHERE tenant_id=? ORDER BY priority DESC, created_at ASC`,
		tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]*model.SamplingPolicy, 0)
	for rows.Next() {
		p, err := scanPolicy(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// UpdatePolicy 更新策略字段（保留 ID/租户/创建时间）。
func (s *Store) UpdatePolicy(ctx context.Context, p *model.SamplingPolicy) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE policies SET name=?, service_pattern=?, operation_pattern=?, sample_rate=?,
			keep_error=?, priority=?, active=?, updated_at=?
		 WHERE id=?`,
		p.Name, p.ServicePattern, p.OperationPattern, p.SampleRate,
		boolInt(p.KeepError), p.Priority, boolInt(p.Active),
		p.UpdatedAt.Format(timeLayout), p.ID)
	return err
}

// DeactivatePolicy 停用策略。
func (s *Store) DeactivatePolicy(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx,
		`UPDATE policies SET active=0, updated_at=? WHERE id=?`, nowISO(), id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return model.ErrNotFound
	}
	return nil
}

// CountActivePolicies 统计租户生效策略数。
func (s *Store) CountActivePolicies(ctx context.Context, tenantID string) (int, error) {
	return scanRowCount(s.db.QueryRowContext(ctx,
		`SELECT COUNT(1) FROM policies WHERE tenant_id=? AND active=1`, tenantID))
}

func scanPolicy(r rowScanner) (*model.SamplingPolicy, error) {
	var (
		p                 model.SamplingPolicy
		keepError, active int
		created, updated  string
	)
	err := r.Scan(&p.ID, &p.TenantID, &p.Name, &p.ServicePattern, &p.OperationPattern,
		&p.SampleRate, &keepError, &p.Priority, &active, &created, &updated)
	if err == sql.ErrNoRows {
		return nil, model.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("scan policy: %w", err)
	}
	p.KeepError = keepError != 0
	p.Active = active != 0
	p.CreatedAt = parseTime(created)
	p.UpdatedAt = parseTime(updated)
	return &p, nil
}

// marshalPolicies 序列化策略集合（封存快照用）。
func marshalPolicies(ps []*model.SamplingPolicy) string {
	data, _ := json.Marshal(ps)
	return string(data)
}
