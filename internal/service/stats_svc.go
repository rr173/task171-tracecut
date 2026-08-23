package service

import (
	"context"
	"time"

	"task171-tracecut/internal/model"
	"task171-tracecut/internal/store"
)

// statsService 汇总全局统计指标（供 /api/stats 与健康检查使用）。
type statsService struct {
	store *store.Store
}

func newStatsService(st *store.Store) *statsService {
	return &statsService{store: st}
}

// GlobalStats 描述租户级别的全局统计。
type GlobalStats struct {
	TenantID        string    `json:"tenant_id"`
	BatchTotal      int       `json:"batch_total"`
	BatchSealed     int       `json:"batch_sealed"`
	BatchDiagnosed  int       `json:"batch_diagnosed"`
	SpanTotal       int       `json:"span_total"`
	TraceTotal      int       `json:"trace_total"`
	ConflictTotal   int       `json:"conflict_total"`
	BreakpointTotal int       `json:"breakpoint_total"`
	DiagnosticTotal int       `json:"diagnostic_total"`
	DiagnosticPending int     `json:"diagnostic_pending"`
	RuleTotal       int       `json:"rule_total"`
	RuleActive      int       `json:"rule_active"`
	RuleMatches     int       `json:"rule_matches"`
	SealTotal       int       `json:"seal_total"`
	GeneratedAt     time.Time `json:"generated_at"`
}

// Gather 汇总租户全局统计。通过多次计数查询聚合，
// 牺牲少量性能换取 SQLite 单连接下的稳定读取。
func (s *statsService) Gather(ctx context.Context, tenantID string) (*GlobalStats, error) {
	g := &GlobalStats{TenantID: tenantID, GeneratedAt: time.Now().UTC()}

	// 批次统计。
	batches, err := s.store.ListBatches(ctx, tenantID, 500, 0)
	if err != nil {
		return nil, err
	}
	g.BatchTotal = len(batches)
	for _, b := range batches {
		g.SpanTotal += b.SpanCount
		g.TraceTotal += b.TraceCount
		g.ConflictTotal += b.ConflictCount
		g.BreakpointTotal += b.BreakpointCount
		switch b.Status {
		case model.BatchSealed:
			g.BatchSealed++
		case model.BatchDiagnosed:
			g.BatchDiagnosed++
		}
	}

	// 诊断统计（跨批次累加）。
	diagTotal, diagPending := 0, 0
	for _, b := range batches {
		t, p, err := s.store.CountDiagnostics(ctx, b.ID)
		if err != nil {
			return nil, err
		}
		diagTotal += t
		diagPending += p
	}
	g.DiagnosticTotal = diagTotal
	g.DiagnosticPending = diagPending

	// 规则统计。
	total, active, matches, err := s.store.RuleStats(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	g.RuleTotal = total
	g.RuleActive = active
	g.RuleMatches = matches

	// 封存统计。
	seals, err := s.store.ListSealSnapshots(ctx, tenantID, 200)
	if err != nil {
		return nil, err
	}
	g.SealTotal = len(seals)
	return g, nil
}
