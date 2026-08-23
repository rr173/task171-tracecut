// Package policy 实现采样策略模块：登记服务采样策略与传播约定，
// 并基于策略解释 span 是否应被保留。策略按优先级匹配 span 的服务与操作，
// 错误保留（KeepError）与哈希稳定采样共同决定取舍。
package policy

import (
	"context"
	"fmt"
	"sort"
	"time"

	"task171-tracecut/internal/model"
	"task171-tracecut/internal/store"
)

// Service 是策略模块的外观。
type Service struct {
	store *store.Store
}

// NewService 构造策略服务。
func NewService(st *store.Store) *Service {
	return &Service{store: st}
}

// Create 登记一条采样策略。
func (s *Service) Create(ctx context.Context, tenantID string, in model.SamplingPolicy) (*model.SamplingPolicy, error) {
	if err := model.ValidatePattern(in.ServicePattern); err != nil {
		return nil, err
	}
	if err := model.ValidatePattern(in.OperationPattern); err != nil {
		return nil, err
	}
	p := model.NewSamplingPolicy(tenantID, in.Name, in.ServicePattern, in.OperationPattern,
		in.SampleRate, in.KeepError, in.Priority)
	if err := p.Validate(); err != nil {
		return nil, err
	}
	if err := s.store.CreatePolicy(ctx, p); err != nil {
		return nil, fmt.Errorf("create policy: %w", err)
	}
	return p, nil
}

// Update 更新策略。
func (s *Service) Update(ctx context.Context, id string, in model.SamplingPolicy) (*model.SamplingPolicy, error) {
	p, err := s.store.GetPolicy(ctx, id)
	if err != nil {
		return nil, err
	}
	if in.Name != "" {
		p.Name = in.Name
	}
	if in.ServicePattern != "" {
		if err := model.ValidatePattern(in.ServicePattern); err != nil {
			return nil, err
		}
		p.ServicePattern = in.ServicePattern
	}
	if in.OperationPattern != "" {
		if err := model.ValidatePattern(in.OperationPattern); err != nil {
			return nil, err
		}
		p.OperationPattern = in.OperationPattern
	}
	if in.SampleRate >= 0 && in.SampleRate <= 100 {
		p.SampleRate = in.SampleRate
	}
	p.KeepError = in.KeepError
	if in.Priority != 0 {
		p.Priority = in.Priority
	}
	if err := p.Validate(); err != nil {
		return nil, err
	}
	p.UpdatedAt = time.Now().UTC()
	if err := s.store.UpdatePolicy(ctx, p); err != nil {
		return nil, fmt.Errorf("update policy: %w", err)
	}
	return p, nil
}

// List 列出租户策略。
func (s *Service) List(ctx context.Context, tenantID string) ([]*model.SamplingPolicy, error) {
	return s.store.ListPolicies(ctx, tenantID)
}

// Get 读取策略详情。
func (s *Service) Get(ctx context.Context, id string) (*model.SamplingPolicy, error) {
	return s.store.GetPolicy(ctx, id)
}

// Resolve 为给定 span 解析最匹配的生效策略（按优先级降序、创建时间升序取首个命中）。
func (s *Service) Resolve(ctx context.Context, tenantID, service, operation string) (*model.SamplingPolicy, error) {
	ps, err := s.store.ListPolicies(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	sort.SliceStable(ps, func(i, j int) bool {
		if ps[i].Priority != ps[j].Priority {
			return ps[i].Priority > ps[j].Priority
		}
		return ps[i].CreatedAt.Before(ps[j].CreatedAt)
	})
	for _, p := range ps {
		if !p.Active {
			continue
		}
		if p.Matches(service, operation) {
			return p, nil
		}
	}
	return nil, nil
}

// Snapshot 返回租户当前全部生效策略（用于批次封存时的策略快照）。
func (s *Service) Snapshot(ctx context.Context, tenantID string) ([]*model.SamplingPolicy, error) {
	ps, err := s.store.ListPolicies(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	out := make([]*model.SamplingPolicy, 0)
	for _, p := range ps {
		if p.Active {
			out = append(out, p)
		}
	}
	return out, nil
}

// Evaluate 判断一个 span 是否应被保留：
//   - 命中策略且策略要求保留 → 保留；
//   - 命中策略且策略要求丢弃 → 丢弃（sampled_out）；
//   - 未命中任何策略 → 默认保留（无策略不做解释）。
func (s *Service) Evaluate(ctx context.Context, tenantID string, sp *model.Span) (kept bool, pol *model.SamplingPolicy, err error) {
	pol, err = s.Resolve(ctx, tenantID, sp.Service, sp.Operation)
	if err != nil {
		return false, nil, err
	}
	if pol == nil {
		return true, nil, nil
	}
	return pol.ShouldKeep(sp.TraceID, sp.SpanID, sp.IsError()), pol, nil
}
