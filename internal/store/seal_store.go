package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"task171-tracecut/internal/model"
)

// CreateSealSnapshot 持久化封存快照（幂等：同批次只存一份）。
func (s *Store) CreateSealSnapshot(ctx context.Context, snap *model.SealSnapshot) error {
	hashes, _ := json.Marshal(snap.SpanHashes)
	pols, _ := json.Marshal(snap.Policies)
	diags, _ := json.Marshal(snap.Diagnostics)
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO seal_snapshots (id, batch_id, tenant_id, span_count, span_hashes,
			policies, diagnostics, breakpoint_count, sealed_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(batch_id) DO NOTHING`,
		snap.ID, snap.BatchID, snap.TenantID, snap.SpanCount, string(hashes),
		string(pols), string(diags), snap.BreakpointCount, snap.SealedAt.Format(timeLayout))
	return err
}

// GetSealSnapshot 按批次读取封存快照。
func (s *Store) GetSealSnapshot(ctx context.Context, batchID string) (*model.SealSnapshot, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id, batch_id, tenant_id, span_count, span_hashes, policies, diagnostics,
			breakpoint_count, sealed_at
		 FROM seal_snapshots WHERE batch_id=?`, batchID)
	return scanSealSnapshot(row)
}

// ListSealSnapshots 列出全部封存快照（按封存时间倒序）。
func (s *Store) ListSealSnapshots(ctx context.Context, tenantID string, limit int) ([]*model.SealSnapshot, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, batch_id, tenant_id, span_count, span_hashes, policies, diagnostics,
			breakpoint_count, sealed_at
		 FROM seal_snapshots WHERE tenant_id=? ORDER BY sealed_at DESC LIMIT ?`,
		tenantID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]*model.SealSnapshot, 0)
	for rows.Next() {
		snap, err := scanSealSnapshot(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, snap)
	}
	return out, rows.Err()
}

func scanSealSnapshot(r rowScanner) (*model.SealSnapshot, error) {
	var (
		snap                model.SealSnapshot
		hashesJSON, polJSON string
		diagJSON, sealedAt  string
	)
	err := r.Scan(&snap.ID, &snap.BatchID, &snap.TenantID, &snap.SpanCount, &hashesJSON,
		&polJSON, &diagJSON, &snap.BreakpointCount, &sealedAt)
	if err == sql.ErrNoRows {
		return nil, model.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("scan seal snapshot: %w", err)
	}
	_ = json.Unmarshal([]byte(hashesJSON), &snap.SpanHashes)
	_ = json.Unmarshal([]byte(polJSON), &snap.Policies)
	_ = json.Unmarshal([]byte(diagJSON), &snap.Diagnostics)
	if snap.SpanHashes == nil {
		snap.SpanHashes = []string{}
	}
	if snap.Policies == nil {
		snap.Policies = []*model.SamplingPolicy{}
	}
	if snap.Diagnostics == nil {
		snap.Diagnostics = []*model.Diagnostic{}
	}
	snap.SealedAt = parseTime(sealedAt)
	return &snap, nil
}
