package model

import "time"

// ChainStatus 表示一条 trace 的因果链重建结果状态。
type ChainStatus string

const (
	// ChainBuilding 构建中：证据不足或重建尚未完成。
	ChainBuilding ChainStatus = "building"
	// ChainContinuous 连续：从根到所有叶子均完整无断点。
	ChainContinuous ChainStatus = "continuous"
	// ChainTruncated 截断：至少存在一个断点，链路不完整。
	ChainTruncated ChainStatus = "truncated"
	// ChainCyclic 存在环：span 父子关系形成环路。
	ChainCyclic ChainStatus = "cyclic"
)

// BreakpointKind 表示截断断点的类型。
type BreakpointKind string

const (
	// BpOrphan 孤儿断点：span 缺父且非根。
	BpOrphan BreakpointKind = "orphan"
	// BpTimeConflict 时间冲突断点：时间倒置或区间非法。
	BpTimeConflict BreakpointKind = "time_conflict"
	// BpSamplingViolation 采样违例断点：策略应保留但子 span 缺失。
	BpSamplingViolation BreakpointKind = "sampling_violation"
	// BpPropagationMissing 传播缺失断点：父存在但消息边界未传上下文。
	BpPropagationMissing BreakpointKind = "propagation_missing"
	// BpCycle 环断点：父子关系成环。
	BpCycle BreakpointKind = "cycle"
)

// Breakpoint 表示因果链上的一个截断点，携带定位信息与解释。
type Breakpoint struct {
	ID          string         `json:"id"`
	BatchID     string         `json:"batch_id"`
	TraceID     string         `json:"trace_id"`
	Kind        BreakpointKind `json:"kind"`
	SpanID      string         `json:"span_id,omitempty"`
	ParentID    string         `json:"parent_id,omitempty"`
	Service     string         `json:"service,omitempty"`
	Operation   string         `json:"operation,omitempty"`
	Detail      string         `json:"detail"`
	Expectation string         `json:"expectation"`
	EvidenceRef string         `json:"evidence_ref,omitempty"`
	CreatedAt   time.Time      `json:"created_at"`
}

// NewBreakpoint 构造断点。
func NewBreakpoint(batchID, traceID string, kind BreakpointKind, spanID, parentID string, detail, expectation string) *Breakpoint {
	return &Breakpoint{
		ID:          NewID("bp"),
		BatchID:     batchID,
		TraceID:     traceID,
		Kind:        kind,
		SpanID:      spanID,
		ParentID:    parentID,
		Detail:      detail,
		Expectation: expectation,
		CreatedAt:   time.Now().UTC(),
	}
}

// Chain 表示一条 trace 的重建结果：节点、边、断点与状态。
type Chain struct {
	TraceID      string        `json:"trace_id"`
	BatchID      string        `json:"batch_id"`
	TenantID     string        `json:"tenant_id"`
	Status       ChainStatus   `json:"status"`
	Spans        []*Span       `json:"spans"`
	Edges        []ChainEdge   `json:"edges"`
	Breakpoints  []*Breakpoint `json:"breakpoints"`
	RootSpanID   string        `json:"root_span_id,omitempty"`
	Depth        int           `json:"depth"`
	MissingCount int           `json:"missing_count"`
	RebuiltAt    time.Time     `json:"rebuilt_at"`
}

// ChainEdge 表示 span 之间的父-子传播边。
type ChainEdge struct {
	ParentSpanID string `json:"parent_span_id"`
	ChildSpanID  string `json:"child_span_id"`
	ViaMessage   bool   `json:"via_message"` // 是否经消息传播（异步边界）
	Topic        string `json:"topic,omitempty"`
}

// NewChain 构造空链路结果。
func NewChain(batchID, tenantID, traceID string) *Chain {
	return &Chain{
		TraceID:     traceID,
		BatchID:     batchID,
		TenantID:    tenantID,
		Status:      ChainBuilding,
		Spans:       make([]*Span, 0),
		Edges:       make([]ChainEdge, 0),
		Breakpoints: make([]*Breakpoint, 0),
		RebuiltAt:   time.Now().UTC(),
	}
}
