package model

import (
	"encoding/json"
	"time"
)

// SpanStatus 表示单个 span 在重建后所处的分类状态。
type SpanStatus string

const (
	// SpanComplete 完整：父链完整、时间自洽、符合采样策略。
	SpanComplete SpanStatus = "complete"
	// SpanOrphan 孤儿：父 span 缺失，且自身不是根 span。
	SpanOrphan SpanStatus = "orphan"
	// SpanTimeConflict 时间冲突：时间倒置或区间不合法。
	SpanTimeConflict SpanStatus = "time_conflict"
	// SpanSampledOut 采样省略：策略预期应保留却缺失或未被保留。
	SpanSampledOut SpanStatus = "sampled_out"
	// SpanPropagationMissing 传播缺失：父存在但上下文未传播（消息边界）。
	SpanPropagationMissing SpanStatus = "propagation_missing"
	// SpanConflict 内容冲突：相同 spanID 收到不一致内容，保留证据不覆盖。
	SpanConflict SpanStatus = "conflict"
)

// Span 是追踪的最小单元，表示一次服务调用或消息处理片段。
type Span struct {
	ID            string     `json:"id"`
	BatchID       string     `json:"batch_id"`
	TenantID      string     `json:"tenant_id"`
	TraceID       string     `json:"trace_id"`
	SpanID        string     `json:"span_id"`
	ParentSpanID  string     `json:"parent_span_id,omitempty"`
	Service       string     `json:"service"`
	Operation     string     `json:"operation"`
	StartUs       int64      `json:"start_us"` // 微秒级时间戳
	EndUs         int64      `json:"end_us"`
	StatusCode    string     `json:"status_code"` // ok | error
	Attributes    []KVPair   `json:"attributes,omitempty"`
	ContentHash   string     `json:"content_hash"`
	Status        SpanStatus `json:"status"`
	IsRoot        bool       `json:"is_root"`
	ArrivalSeq    int64      `json:"arrival_seq"`
	IngestedAt    time.Time  `json:"ingested_at"`
}

// KVPair 表示 span 上任意键值属性。
type KVPair struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// NewSpan 由摄取输入构造 span 实体，计算内容哈希并分配到达序号。
func NewSpan(batchID, tenantID, traceID, spanID, parentID, service, operation string,
	startUs, endUs int64, statusCode string, attrs []KVPair, arrivalSeq int64) *Span {
	return &Span{
		ID:           NewID("span"),
		BatchID:      batchID,
		TenantID:     tenantID,
		TraceID:      traceID,
		SpanID:       spanID,
		ParentSpanID: parentID,
		Service:      service,
		Operation:    operation,
		StartUs:      startUs,
		EndUs:        endUs,
		StatusCode:   statusCode,
		Attributes:   attrs,
		Status:       SpanComplete,
		IsRoot:       parentID == "",
		ArrivalSeq:   arrivalSeq,
		IngestedAt:   time.Now().UTC(),
	}
}

// RawFingerprint 返回用于冲突检测的原始内容指纹（不包含状态与序号）。
func (s *Span) RawFingerprint() string {
	obj := struct {
		TraceID      string   `json:"t"`
		SpanID       string   `json:"s"`
		ParentSpanID string   `json:"p,omitempty"`
		Service      string   `json:"sv"`
		Operation    string   `json:"op"`
		StartUs      int64    `json:"st"`
		EndUs        int64    `json:"en"`
		StatusCode   string   `json:"sc"`
		Attributes   []KVPair `json:"a,omitempty"`
	}{
		TraceID: s.TraceID, SpanID: s.SpanID, ParentSpanID: s.ParentSpanID,
		Service: s.Service, Operation: s.Operation,
		StartUs: s.StartUs, EndUs: s.EndUs, StatusCode: s.StatusCode, Attributes: s.Attributes,
	}
	data, _ := json.Marshal(obj)
	return ContentHash(data)
}

// Validate 执行 span 的基础合法性校验（不含跨 span 语义）。
func (s *Span) Validate() error {
	if s.TraceID == "" || s.SpanID == "" {
		return Wrap(ErrInvalidInput, s.ID, "trace_id and span_id are required")
	}
	if s.Service == "" {
		return Wrap(ErrInvalidInput, s.ID, "service is required")
	}
	if s.EndUs < s.StartUs {
		return Wrap(ErrTimeInversion, s.ID, "span end before start")
	}
	if s.SpanID == s.ParentSpanID {
		return Wrap(ErrInvalidInput, s.ID, "span cannot be its own parent")
	}
	return nil
}

// IsError 判断 span 是否携带错误状态。
func (s *Span) IsError() bool { return s.StatusCode == "error" }
