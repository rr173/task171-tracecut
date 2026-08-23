package diagnose

import (
	"context"

	"task171-tracecut/internal/model"
	"task171-tracecut/internal/store"
)

// EvidenceAssembler 为诊断补充跨模块证据（策略解释、消息关联等），
// 使诊断结论可复现、可审计。
type EvidenceAssembler struct {
	store *store.Store
}

// NewEvidenceAssembler 构造证据装配器。
func NewEvidenceAssembler(st *store.Store) *EvidenceAssembler {
	return &EvidenceAssembler{store: st}
}

// Assemble 为已生成的诊断补充上下文证据：
//   - span 原始属性与到达序号；
//   - 关联的消息传播边；
//   - 批次快照信息（若已封存）。
// 仅当证据项尚未存在时追加，保持幂等。
func (a *EvidenceAssembler) Assemble(ctx context.Context, d *model.Diagnostic) error {
	if d.SpanID == "" {
		return nil
	}
	sp, err := a.store.GetSpanByInternalID(ctx, d.SpanID)
	if err == nil {
		if sp.Service != "" {
			d.Service = sp.Service
			d.Operation = sp.Operation
		}
		a.appendOnce(d, "service", sp.Service, "fact")
		a.appendOnce(d, "operation", sp.Operation, "fact")
		a.appendOnce(d, "arrival_seq", itoa(sp.ArrivalSeq), "fact")
		for _, kv := range sp.Attributes {
			a.appendOnce(d, "attr_"+kv.Key, kv.Value, "fact")
		}
	}
	// 消息关联证据。
	links, err := a.store.ListMessageLinksBySpan(ctx, d.BatchID, d.SpanID)
	if err == nil {
		for _, l := range links {
			a.appendOnce(d, "message_"+string(l.Direction), l.Topic+"/"+l.MessageID, "fact")
		}
	}
	return nil
}

// appendOnce 幂等追加证据。
func (a *EvidenceAssembler) appendOnce(d *model.Diagnostic, key, value, kind string) {
	if value == "" {
		return
	}
	for _, e := range d.Evidence {
		if e.Key == key {
			return
		}
	}
	d.AddEvidence(key, value, kind)
}

// itoa 简易 int64 转字符串。
func itoa(v int64) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	buf := [20]byte{}
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
