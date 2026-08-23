package model

import "time"

// RuleException 表示可复现的截断规则例外。工程师确认诊断后，
// 服务把成因归纳为规则；后续相同特征的断点可自动归类，无需重复诊断。
type RuleException struct {
	ID                string         `json:"id"`
	TenantID          string         `json:"tenant_id"`
	Name              string         `json:"name"`
	Kind              BreakpointKind `json:"kind"`
	ServicePattern    string         `json:"service_pattern"`
	OperationPattern  string         `json:"operation_pattern"`
	Reason            string         `json:"reason"`
	SourceDiagnostics []string       `json:"source_diagnostics"`
	AutoClassify      bool           `json:"auto_classify"`
	Active            bool           `json:"active"`
	MatchCount        int            `json:"match_count"`
	CreatedAt         time.Time      `json:"created_at"`
	UpdatedAt         time.Time      `json:"updated_at"`
}

// NewRuleException 构造规则例外。
func NewRuleException(tenantID, name string, kind BreakpointKind,
	servicePattern, operationPattern, reason string, autoClassify bool) *RuleException {
	now := time.Now().UTC()
	return &RuleException{
		ID:               NewID("rule"),
		TenantID:         tenantID,
		Name:             name,
		Kind:             kind,
		ServicePattern:   servicePattern,
		OperationPattern: operationPattern,
		Reason:           reason,
		SourceDiagnostics: make([]string, 0),
		AutoClassify:     autoClassify,
		Active:           true,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
}

// Matches 判断规则是否匹配给定断点特征。
func (r *RuleException) Matches(kind BreakpointKind, service, operation string) bool {
	if !r.Active {
		return false
	}
	if r.Kind != kind {
		return false
	}
	if !prefixMatch(r.ServicePattern, service) || !prefixMatch(r.OperationPattern, operation) {
		return false
	}
	return true
}

// RecordMatch 记录一次自动归类命中。
func (r *RuleException) RecordMatch() {
	r.MatchCount++
	r.UpdatedAt = time.Now().UTC()
}

// SealSnapshot 表示批次封存时的不可变快照：
// 保存原始 span 内容哈希与当时生效的策略集合，防止后续用新策略重新解释封存批次。
type SealSnapshot struct {
	ID                 string           `json:"id"`
	BatchID            string           `json:"batch_id"`
	TenantID           string           `json:"tenant_id"`
	SpanCount          int              `json:"span_count"`
	SpanHashes         []string         `json:"span_hashes"`
	Policies           []*SamplingPolicy `json:"policies"`
	Diagnostics        []*Diagnostic    `json:"diagnostics"`
	BreakpointCount    int              `json:"breakpoint_count"`
	SealedAt           time.Time        `json:"sealed_at"`
}

// NewSealSnapshot 构造封存快照。
func NewSealSnapshot(batchID, tenantID string, spanCount int, hashes []string,
	policies []*SamplingPolicy, diagnostics []*Diagnostic, bpCount int) *SealSnapshot {
	return &SealSnapshot{
		ID:              NewID("seal"),
		BatchID:         batchID,
		TenantID:        tenantID,
		SpanCount:       spanCount,
		SpanHashes:      hashes,
		Policies:        policies,
		Diagnostics:     diagnostics,
		BreakpointCount: bpCount,
		SealedAt:        time.Now().UTC(),
	}
}
