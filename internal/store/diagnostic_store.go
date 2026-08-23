package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"task171-tracecut/internal/model"
)

// CreateDiagnostic 持久化诊断。
func (s *Store) CreateDiagnostic(ctx context.Context, d *model.Diagnostic) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO diagnostics (id, batch_id, tenant_id, trace_id, kind, span_id, parent_id,
			service, operation, severity, status, summary, evidence, rule_id, confirmed_by,
			confirmed_at, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		d.ID, d.BatchID, d.TenantID, d.TraceID, string(d.Kind), d.SpanID, d.ParentID,
		d.Service, d.Operation, d.Severity, string(d.Status), d.Summary, d.EvidenceJSON(),
		d.RuleID, d.ConfirmedBy, isoPtr(d.ConfirmedAt),
		d.CreatedAt.Format(timeLayout), d.UpdatedAt.Format(timeLayout))
	return err
}

// GetDiagnostic 读取诊断。
func (s *Store) GetDiagnostic(ctx context.Context, id string) (*model.Diagnostic, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id, batch_id, tenant_id, trace_id, kind, span_id, parent_id, service, operation,
			severity, status, summary, evidence, rule_id, confirmed_by, confirmed_at,
			created_at, updated_at
		 FROM diagnostics WHERE id=?`, id)
	return scanDiagnostic(row)
}

// ListDiagnostics 按批次列出诊断（可按状态过滤）。
func (s *Store) ListDiagnostics(ctx context.Context, batchID string, status string, limit, offset int) ([]*model.Diagnostic, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	var (
		rows *sql.Rows
		err  error
	)
	if status != "" {
		rows, err = s.db.QueryContext(ctx,
			`SELECT id, batch_id, tenant_id, trace_id, kind, span_id, parent_id, service, operation,
				severity, status, summary, evidence, rule_id, confirmed_by, confirmed_at,
				created_at, updated_at
			 FROM diagnostics WHERE batch_id=? AND status=? ORDER BY severity DESC, created_at ASC LIMIT ? OFFSET ?`,
			batchID, status, limit, offset)
	} else {
		rows, err = s.db.QueryContext(ctx,
			`SELECT id, batch_id, tenant_id, trace_id, kind, span_id, parent_id, service, operation,
				severity, status, summary, evidence, rule_id, confirmed_by, confirmed_at,
				created_at, updated_at
			 FROM diagnostics WHERE batch_id=? ORDER BY severity DESC, created_at ASC LIMIT ? OFFSET ?`,
			batchID, limit, offset)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]*model.Diagnostic, 0)
	for rows.Next() {
		d, err := scanDiagnostic(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// ListDiagnosticsByTrace 按批次+trace 列出诊断。
func (s *Store) ListDiagnosticsByTrace(ctx context.Context, batchID, traceID string) ([]*model.Diagnostic, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, batch_id, tenant_id, trace_id, kind, span_id, parent_id, service, operation,
			severity, status, summary, evidence, rule_id, confirmed_by, confirmed_at,
			created_at, updated_at
		 FROM diagnostics WHERE batch_id=? AND trace_id=? ORDER BY severity DESC, created_at ASC`,
		batchID, traceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]*model.Diagnostic, 0)
	for rows.Next() {
		d, err := scanDiagnostic(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// UpdateDiagnostic 更新诊断状态字段。
func (s *Store) UpdateDiagnostic(ctx context.Context, d *model.Diagnostic) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE diagnostics SET status=?, rule_id=?, confirmed_by=?, confirmed_at=?, updated_at=?
		 WHERE id=?`,
		string(d.Status), d.RuleID, d.ConfirmedBy, isoPtr(d.ConfirmedAt),
		d.UpdatedAt.Format(timeLayout), d.ID)
	return err
}

// CountDiagnostics 统计批次内诊断总数与待处理数。
func (s *Store) CountDiagnostics(ctx context.Context, batchID string) (total, pending int, err error) {
	if err = s.db.QueryRowContext(ctx,
		`SELECT COUNT(1) FROM diagnostics WHERE batch_id=?`, batchID).Scan(&total); err != nil {
		return 0, 0, err
	}
	if err = s.db.QueryRowContext(ctx,
		`SELECT COUNT(1) FROM diagnostics WHERE batch_id=? AND status='pending'`, batchID).Scan(&pending); err != nil {
		return 0, 0, err
	}
	return total, pending, nil
}

func scanDiagnostic(r rowScanner) (*model.Diagnostic, error) {
	var (
		d                 model.Diagnostic
		kind, status      string
		evidence, ruleID  string
		confirmedBy, confAt string
		created, updated  string
	)
	err := r.Scan(&d.ID, &d.BatchID, &d.TenantID, &d.TraceID, &kind, &d.SpanID, &d.ParentID,
		&d.Service, &d.Operation, &d.Severity, &status, &d.Summary, &evidence, &ruleID,
		&confirmedBy, &confAt, &created, &updated)
	if err == sql.ErrNoRows {
		return nil, model.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("scan diagnostic: %w", err)
	}
	d.Kind = model.BreakpointKind(kind)
	d.Status = model.DiagnosticStatus(status)
	d.RuleID = ruleID
	d.ConfirmedBy = confirmedBy
	if confAt != "" {
		t := parseTime(confAt)
		d.ConfirmedAt = &t
	}
	d.CreatedAt = parseTime(created)
	d.UpdatedAt = parseTime(updated)
	_ = json.Unmarshal([]byte(evidence), &d.Evidence)
	if d.Evidence == nil {
		d.Evidence = []model.EvidenceItem{}
	}
	return &d, nil
}

// isoPtr 把时间指针序列化为存储字符串。
func isoPtr(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Format(timeLayout)
}
