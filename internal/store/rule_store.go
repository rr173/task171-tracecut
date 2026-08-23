package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"task171-tracecut/internal/model"
)

// CreateRule 持久化规则例外。
func (s *Store) CreateRule(ctx context.Context, r *model.RuleException) error {
	src, _ := json.Marshal(r.SourceDiagnostics)
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO rules (id, tenant_id, name, kind, service_pattern, operation_pattern,
			reason, source_diagnostics, auto_classify, active, match_count, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		r.ID, r.TenantID, r.Name, string(r.Kind), r.ServicePattern, r.OperationPattern,
		r.Reason, string(src), boolInt(r.AutoClassify), boolInt(r.Active), r.MatchCount,
		r.CreatedAt.Format(timeLayout), r.UpdatedAt.Format(timeLayout))
	return err
}

// GetRule 读取规则。
func (s *Store) GetRule(ctx context.Context, id string) (*model.RuleException, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id, tenant_id, name, kind, service_pattern, operation_pattern, reason,
			source_diagnostics, auto_classify, active, match_count, created_at, updated_at
		 FROM rules WHERE id=?`, id)
	return scanRule(row)
}

// ListRules 列出租户规则（可按 kind 过滤）。
func (s *Store) ListRules(ctx context.Context, tenantID, kind string) ([]*model.RuleException, error) {
	var (
		rows *sql.Rows
		err  error
	)
	if kind != "" {
		rows, err = s.db.QueryContext(ctx,
			`SELECT id, tenant_id, name, kind, service_pattern, operation_pattern, reason,
				source_diagnostics, auto_classify, active, match_count, created_at, updated_at
			 FROM rules WHERE tenant_id=? AND kind=? ORDER BY created_at DESC`,
			tenantID, kind)
	} else {
		rows, err = s.db.QueryContext(ctx,
			`SELECT id, tenant_id, name, kind, service_pattern, operation_pattern, reason,
				source_diagnostics, auto_classify, active, match_count, created_at, updated_at
			 FROM rules WHERE tenant_id=? ORDER BY created_at DESC`,
			tenantID)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]*model.RuleException, 0)
	for rows.Next() {
		r, err := scanRule(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// UpdateRule 更新规则（名称/原因/开关/命中数）。
func (s *Store) UpdateRule(ctx context.Context, r *model.RuleException) error {
	src, _ := json.Marshal(r.SourceDiagnostics)
	_, err := s.db.ExecContext(ctx,
		`UPDATE rules SET name=?, service_pattern=?, operation_pattern=?, reason=?,
			source_diagnostics=?, auto_classify=?, active=?, match_count=?, updated_at=?
		 WHERE id=?`,
		r.Name, r.ServicePattern, r.OperationPattern, r.Reason, string(src),
		boolInt(r.AutoClassify), boolInt(r.Active), r.MatchCount,
		r.UpdatedAt.Format(timeLayout), r.ID)
	return err
}

// DeleteRule 删除规则。
func (s *Store) DeleteRule(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM rules WHERE id=?`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return model.ErrNotFound
	}
	return nil
}

// CountActiveRules 统计租户生效规则数。
func (s *Store) CountActiveRules(ctx context.Context, tenantID string) (int, error) {
	return scanRowCount(s.db.QueryRowContext(ctx,
		`SELECT COUNT(1) FROM rules WHERE tenant_id=? AND active=1`, tenantID))
}

// RuleStats 统计租户规则总数、生效数与累计命中数。
func (s *Store) RuleStats(ctx context.Context, tenantID string) (total, active, matches int, err error) {
	var activeCount int
	if err = s.db.QueryRowContext(ctx,
		`SELECT COUNT(1) FROM rules WHERE tenant_id=?`, tenantID).Scan(&total); err != nil {
		return 0, 0, 0, err
	}
	if err = s.db.QueryRowContext(ctx,
		`SELECT COUNT(1) FROM rules WHERE tenant_id=? AND active=1`, tenantID).Scan(&activeCount); err != nil {
		return 0, 0, 0, err
	}
	active = activeCount
	if err = s.db.QueryRowContext(ctx,
		`SELECT COALESCE(SUM(match_count), 0) FROM rules WHERE tenant_id=?`, tenantID).Scan(&matches); err != nil {
		return 0, 0, 0, err
	}
	return total, active, matches, nil
}

func scanRule(r rowScanner) (*model.RuleException, error) {
	var (
		rule                  model.RuleException
		kind                  string
		src                   string
		autoClassify, active  int
		created, updated      string
	)
	err := r.Scan(&rule.ID, &rule.TenantID, &rule.Name, &kind, &rule.ServicePattern,
		&rule.OperationPattern, &rule.Reason, &src, &autoClassify, &active,
		&rule.MatchCount, &created, &updated)
	if err == sql.ErrNoRows {
		return nil, model.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("scan rule: %w", err)
	}
	rule.Kind = model.BreakpointKind(kind)
	rule.AutoClassify = autoClassify != 0
	rule.Active = active != 0
	_ = json.Unmarshal([]byte(src), &rule.SourceDiagnostics)
	if rule.SourceDiagnostics == nil {
		rule.SourceDiagnostics = []string{}
	}
	rule.CreatedAt = parseTime(created)
	rule.UpdatedAt = parseTime(updated)
	return &rule, nil
}
