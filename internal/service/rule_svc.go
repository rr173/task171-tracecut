package service

import (
	"context"

	"task171-tracecut/internal/model"
)

// ListRules 列出租户规则。
func (s *Service) ListRules(ctx context.Context, tenantID, kind string) ([]*model.RuleException, error) {
	return s.Rules.List(ctx, tenantID, kind)
}

// GetRule 读取规则。
func (s *Service) GetRule(ctx context.Context, tenantID, id string) (*model.RuleException, error) {
	r, err := s.Rules.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if r.TenantID != tenantID {
		return nil, model.Wrap(model.ErrCrossTenant, id, "rule does not belong to tenant")
	}
	return r, nil
}

// CreateRule 创建规则。
func (s *Service) CreateRule(ctx context.Context, tenantID string, in model.RuleException) (*model.RuleException, error) {
	return s.Rules.Create(ctx, tenantID, in)
}

// DeleteRule 删除规则。
func (s *Service) DeleteRule(ctx context.Context, tenantID, id string) error {
	if _, err := s.GetRule(ctx, tenantID, id); err != nil {
		return err
	}
	return s.Rules.Delete(ctx, id)
}

// ToggleRule 启停规则。
func (s *Service) ToggleRule(ctx context.Context, tenantID, id string, active bool) (*model.RuleException, error) {
	if _, err := s.GetRule(ctx, tenantID, id); err != nil {
		return nil, err
	}
	return s.Rules.ToggleActive(ctx, id, active)
}
