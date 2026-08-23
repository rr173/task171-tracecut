// Package rules 实现规则模块：把工程师确认的诊断归纳为可复现的
// 截断规则例外，并在后续相同链路中自动归类，避免重复人工诊断。
package rules

import (
	"context"
	"fmt"
	"time"

	"task171-tracecut/internal/model"
	"task171-tracecut/internal/store"
)

// Service 是规则模块的外观。
type Service struct {
	store   *store.Store
	matcher *Matcher
}

// NewService 构造规则服务。
func NewService(st *store.Store) *Service {
	return &Service{
		store:   st,
		matcher: NewMatcher(st),
	}
}

// Create 手工登记规则例外。
func (s *Service) Create(ctx context.Context, tenantID string, in model.RuleException) (*model.RuleException, error) {
	if err := model.ValidatePattern(in.ServicePattern); err != nil {
		return nil, err
	}
	if err := model.ValidatePattern(in.OperationPattern); err != nil {
		return nil, err
	}
	r := model.NewRuleException(tenantID, in.Name, in.Kind,
		in.ServicePattern, in.OperationPattern, in.Reason, in.AutoClassify)
	if r.Name == "" {
		r.Name = string(in.Kind) + "-rule"
	}
	if err := s.store.CreateRule(ctx, r); err != nil {
		return nil, fmt.Errorf("create rule: %w", err)
	}
	return r, nil
}

// List 列出租户规则。
func (s *Service) List(ctx context.Context, tenantID, kind string) ([]*model.RuleException, error) {
	return s.store.ListRules(ctx, tenantID, kind)
}

// Get 读取规则详情。
func (s *Service) Get(ctx context.Context, id string) (*model.RuleException, error) {
	return s.store.GetRule(ctx, id)
}

// Delete 删除规则。
func (s *Service) Delete(ctx context.Context, id string) error {
	return s.store.DeleteRule(ctx, id)
}

// ToggleActive 启用/停用规则。
func (s *Service) ToggleActive(ctx context.Context, id string, active bool) (*model.RuleException, error) {
	r, err := s.store.GetRule(ctx, id)
	if err != nil {
		return nil, err
	}
	r.Active = active
	r.UpdatedAt = time.Now().UTC()
	if err := s.store.UpdateRule(ctx, r); err != nil {
		return nil, err
	}
	return r, nil
}

// MatchAutoClassify 对给定断点特征执行规则匹配：
// 命中规则（自动归类开启）时返回规则并累加命中计数。
// 未命中返回 nil。
func (s *Service) MatchAutoClassify(ctx context.Context, tenantID string,
	bp *model.Breakpoint) (*model.RuleException, error) {
	return s.matcher.Match(ctx, tenantID, bp)
}

// MatchExplain 输出规则对断点的匹配解释（无副作用，不累加计数）。
func (s *Service) MatchExplain(ctx context.Context, tenantID string, bp *model.Breakpoint) (string, error) {
	return s.matcher.Explain(ctx, tenantID, bp)
}

// MatchCount 返回规则累计命中次数。
func (s *Service) MatchCount(ctx context.Context, id string) (int, error) {
	r, err := s.store.GetRule(ctx, id)
	if err != nil {
		return 0, err
	}
	return r.MatchCount, nil
}
