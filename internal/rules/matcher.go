package rules

import (
	"context"

	"task171-tracecut/internal/model"
	"task171-tracecut/internal/store"
)

// Matcher 执行规则匹配：给定断点特征（类型 + 服务 + 操作），
// 在租户全部生效规则中查找首个命中，并把命中计数落库。
type Matcher struct {
	store *store.Store
}

// NewMatcher 构造匹配器。
func NewMatcher(st *store.Store) *Matcher {
	return &Matcher{store: st}
}

// Match 查找命中给定断点特征的规则。若命中且规则开启自动归类，
// 累加命中计数并返回规则；否则返回 nil。
func (m *Matcher) Match(ctx context.Context, tenantID string, bp *model.Breakpoint) (*model.RuleException, error) {
	rules, err := m.store.ListRules(ctx, tenantID, "")
	if err != nil {
		return nil, err
	}
	for _, r := range rules {
		if !r.Active {
			continue
		}
		if !r.Matches(bp.Kind, bp.Service, bp.Operation) {
			continue
		}
		if !r.AutoClassify {
			return r, nil // 命中但需人工确认
		}
		// 累加命中计数。
		r.RecordMatch()
		if err := m.store.UpdateRule(ctx, r); err != nil {
			return nil, err
		}
		return r, nil
	}
	return nil, nil
}

// Explain 输出规则对给定断点的匹配解释（诊断证据与调试用）。
func (m *Matcher) Explain(ctx context.Context, tenantID string, bp *model.Breakpoint) (string, error) {
	rules, err := m.store.ListRules(ctx, tenantID, "")
	if err != nil {
		return "", err
	}
	for _, r := range rules {
		if r.Matches(bp.Kind, bp.Service, bp.Operation) {
			return "rule " + r.Name + " (" + r.ID + ") matches: " + r.Reason, nil
		}
	}
	return "no rule matches; pending manual diagnosis", nil
}

// Stats 返回规则库概况（供统计 API）。
func (m *Matcher) Stats(ctx context.Context, tenantID string) (total, active, totalMatches int, err error) {
	rules, err := m.store.ListRules(ctx, tenantID, "")
	if err != nil {
		return 0, 0, 0, err
	}
	for _, r := range rules {
		total++
		if r.Active {
			active++
		}
		totalMatches += r.MatchCount
	}
	return total, active, totalMatches, nil
}
