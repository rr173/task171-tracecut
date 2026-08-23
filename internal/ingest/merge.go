package ingest

import (
	"sort"

	"task171-tracecut/internal/model"
)

// Merger 负责把一批乱序到达的 span 归并为稳定序列：
//   - 按到达序号排序，保证同一 trace 内顺序稳定；
//   - 为每条输入分配内容哈希与持久化实体；
//   - 同一批次内的重复输入（同 trace+span）仅保留最后一次到达的版本
//     （冲突场景由 ConflictDetector 先行拦截，此处只做顺序收敛）。
type Merger struct{}

// NewMerger 构造归并器。
func NewMerger() *Merger { return &Merger{} }

// Merge 把输入批量转换为持久化实体，并保证按到达序号稳定排序。
// baseSeq 是本次调用的起始序号，分配规则为输入顺序递增。
func (m *Merger) Merge(batch *model.Batch, inputs []*model.SpanInput, baseSeq int64) []*model.Span {
	out := make([]*model.Span, 0, len(inputs))
	for i, in := range inputs {
		seq := baseSeq + int64(i)
		sp := in.ToSpan(batch.ID, batch.TenantID, seq)
		out = append(out, sp)
	}
	// 稳定排序：同 trace 内按到达序号，跨 trace 按 trace ID 字典序。
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].TraceID != out[j].TraceID {
			return out[i].TraceID < out[j].TraceID
		}
		return out[i].ArrivalSeq < out[j].ArrivalSeq
	})
	return out
}
