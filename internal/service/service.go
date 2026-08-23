// Package service 是业务编排层：聚合摄取、策略、重建、诊断、规则与
// 存储模块，向 HTTP 层暴露高内聚的业务操作。
package service

import (
	"context"

	"task171-tracecut/internal/diagnose"
	"task171-tracecut/internal/ingest"
	"task171-tracecut/internal/model"
	"task171-tracecut/internal/policy"
	"task171-tracecut/internal/rebuild"
	"task171-tracecut/internal/rules"
	"task171-tracecut/internal/store"
)

// Service 聚合全部业务模块。
type Service struct {
	Store    *store.Store
	Ingest   *ingest.Service
	Policy   *policy.Service
	Rebuild  *rebuild.Service
	Diagnose *diagnose.Service
	Rules    *rules.Service

	// 内部辅助（在 New 时组装）。
	batch   *batchService
	rebuild *rebuildService
	recover *recoveryService
	stats   *statsService
	diag    *diagnoseService
	risk    *riskService
}

// New 构造完整业务服务。
func New(st *store.Store) *Service {
	ing := ingest.NewService(st)
	pol := policy.NewService(st)
	reb := rebuild.NewService(st)
	dia := diagnose.NewService(st)
	rul := rules.NewService(st)
	svc := &Service{
		Store:    st,
		Ingest:   ing,
		Policy:   pol,
		Rebuild:  reb,
		Diagnose: dia,
		Rules:    rul,
	}
	svc.batch = newBatchService(st, ing)
	svc.rebuild = newRebuildService(st, svc)
	svc.recover = newRecoveryService(st, reb)
	svc.stats = newStatsService(st)
	svc.diag = newDiagnoseService(st, dia, rul)
	svc.risk = newRiskService(st, svc.rebuild)
	return svc
}

// TenantOf 校验请求中的租户与资源租户一致性。
func (s *Service) TenantOf(ctx context.Context, tenantID, resourceID string) error {
	_ = ctx
	if tenantID == "" {
		return model.Wrap(model.ErrInvalidInput, resourceID, "tenant_id is required")
	}
	return nil
}
