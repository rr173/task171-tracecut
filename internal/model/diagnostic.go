package model

import (
	"encoding/json"
	"fmt"
	"time"
)

// DiagnosticStatus 表示诊断的生命周期状态。
type DiagnosticStatus string

const (
	// DiagPending 候选：断点已生成但尚未人工确认。
	DiagPending DiagnosticStatus = "pending"
	// DiagConfirmed 已确认：工程师认可该诊断结论。
	DiagConfirmed DiagnosticStatus = "confirmed"
	// DiagRejected 已驳回：工程师认为误报。
	DiagRejected DiagnosticStatus = "rejected"
	// DiagRulified 规则化：诊断已沉淀为可复现的规则例外。
	DiagRulified DiagnosticStatus = "rulified"
)

// Diagnostic 表示对一个断点成因的分类结论，附证据链。
type Diagnostic struct {
	ID            string           `json:"id"`
	BatchID       string           `json:"batch_id"`
	TenantID      string           `json:"tenant_id"`
	TraceID       string           `json:"trace_id"`
	Kind          BreakpointKind   `json:"kind"`
	SpanID        string           `json:"span_id,omitempty"`
	ParentID      string           `json:"parent_id,omitempty"`
	Service       string           `json:"service,omitempty"`
	Operation     string           `json:"operation,omitempty"`
	Severity      int              `json:"severity"` // 1-5，5 最高
	Status        DiagnosticStatus `json:"status"`
	Summary       string           `json:"summary"`
	Evidence      []EvidenceItem   `json:"evidence"`
	RuleID        string           `json:"rule_id,omitempty"`
	ConfirmedBy   string           `json:"confirmed_by,omitempty"`
	ConfirmedAt   *time.Time       `json:"confirmed_at,omitempty"`
	CreatedAt     time.Time        `json:"created_at"`
	UpdatedAt     time.Time        `json:"updated_at"`
}

// EvidenceItem 是一条诊断证据。
type EvidenceItem struct {
	Key   string `json:"key"`
	Value string `json:"value"`
	Kind  string `json:"kind"` // fact | expectation | inference
}

// NewDiagnostic 由断点构造候选诊断。
func NewDiagnostic(batchID, tenantID, traceID string, bp *Breakpoint, severity int, summary string) *Diagnostic {
	now := time.Now().UTC()
	return &Diagnostic{
		ID:          NewID("diag"),
		BatchID:     batchID,
		TenantID:    tenantID,
		TraceID:     traceID,
		Kind:        bp.Kind,
		SpanID:      bp.SpanID,
		ParentID:    bp.ParentID,
		Service:     bp.Service,
		Operation:   bp.Operation,
		Severity:    severity,
		Status:      DiagPending,
		Summary:     summary,
		Evidence:    make([]EvidenceItem, 0),
		CreatedAt:   now,
		UpdatedAt:   now,
	}
}

// AddEvidence 追加一条证据。
func (d *Diagnostic) AddEvidence(key, value, kind string) {
	d.Evidence = append(d.Evidence, EvidenceItem{Key: key, Value: value, Kind: kind})
}

// Confirm 确认诊断。
func (d *Diagnostic) Confirm(by string) error {
	if d.Status == DiagRulified {
		return Wrap(ErrBadState, d.ID, "rulified diagnostic cannot be confirmed")
	}
	if d.Status == DiagRejected {
		return Wrap(ErrBadState, d.ID, "rejected diagnostic cannot be confirmed")
	}
	now := time.Now().UTC()
	d.Status = DiagConfirmed
	d.ConfirmedBy = by
	d.ConfirmedAt = &now
	d.UpdatedAt = now
	return nil
}

// Reject 驳回诊断。
func (d *Diagnostic) Reject(by string) error {
	if d.Status == DiagRulified {
		return Wrap(ErrBadState, d.ID, "rulified diagnostic cannot be rejected")
	}
	now := time.Now().UTC()
	d.Status = DiagRejected
	d.ConfirmedBy = by
	d.UpdatedAt = now
	return nil
}

// Rulify 把已确认诊断规则化为规则例外。
func (d *Diagnostic) Rulify(ruleID string) error {
	if d.Status != DiagConfirmed {
		return Wrap(ErrBadState, d.ID, fmt.Sprintf("only confirmed diagnostic can be rulified, current=%s", d.Status))
	}
	now := time.Now().UTC()
	d.Status = DiagRulified
	d.RuleID = ruleID
	d.UpdatedAt = now
	return nil
}

// EvidenceJSON 序列化证据为 JSON 字符串（用于存储）。
func (d *Diagnostic) EvidenceJSON() string {
	data, _ := json.Marshal(d.Evidence)
	return string(data)
}
