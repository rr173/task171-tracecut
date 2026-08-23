package model

// SpanInput 是摄取接口的输入结构：只携带客户端可提供的字段，
// 服务端字段（ID、状态、哈希、序号、租户）由服务端填充。
type SpanInput struct {
	TraceID      string   `json:"trace_id"`
	SpanID       string   `json:"span_id"`
	ParentSpanID string   `json:"parent_span_id,omitempty"`
	Service      string   `json:"service"`
	Operation    string   `json:"operation"`
	StartUs      int64    `json:"start_us"`
	EndUs        int64    `json:"end_us"`
	StatusCode   string   `json:"status_code"` // ok | error
	Attributes   []KVPair `json:"attributes,omitempty"`
}

// ToSpan 把输入转换为持久化实体（由服务端填充派生字段）。
func (in *SpanInput) ToSpan(batchID, tenantID string, arrivalSeq int64) *Span {
	sp := NewSpan(batchID, tenantID, in.TraceID, in.SpanID, in.ParentSpanID,
		in.Service, in.Operation, in.StartUs, in.EndUs, in.StatusCode, in.Attributes, arrivalSeq)
	sp.ContentHash = sp.RawFingerprint()
	return sp
}

// SpanInputBatch 表示一批 span 摄取请求。
type SpanInputBatch struct {
	Spans []*SpanInput `json:"spans"`
}
