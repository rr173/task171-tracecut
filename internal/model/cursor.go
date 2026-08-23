package model

import "time"

// RebuildPhase 表示重建游标所处的阶段。
type RebuildPhase string

const (
	// PhaseCollecting 收集中：正在合并乱序 span。
	PhaseCollecting RebuildPhase = "collecting"
	// PhaseBuilding 构建中：正在生成因果链。
	PhaseBuilding RebuildPhase = "building"
	// PhaseClassifying 分类中：正在对断点做诊断分类。
	PhaseClassifying RebuildPhase = "classifying"
	// PhaseDone 完成：重建与分类均已完成。
	PhaseDone RebuildPhase = "done"
)

// RebuildCursor 记录批次内每条 trace 的重建进度，支持重启后
// 从未完成处继续，而不必重放全部 span。
type RebuildCursor struct {
	BatchID      string       `json:"batch_id"`
	TraceID      string       `json:"trace_id"`
	Phase        RebuildPhase `json:"phase"`
	LastArrival  int64        `json:"last_arrival"` // 已处理的最后到达序号
	SpanCount    int          `json:"span_count"`
	ChainStatus  ChainStatus  `json:"chain_status"`
	Breakpoints  int          `json:"breakpoints"`
	UpdatedAt    time.Time    `json:"updated_at"`
}

// NewRebuildCursor 构造收集阶段的游标。
func NewRebuildCursor(batchID, traceID string, lastArrival int64) *RebuildCursor {
	return &RebuildCursor{
		BatchID:     batchID,
		TraceID:     traceID,
		Phase:       PhaseCollecting,
		LastArrival: lastArrival,
		ChainStatus: ChainBuilding,
		UpdatedAt:   time.Now().UTC(),
	}
}

// Advance 推进游标到下一阶段。
func (c *RebuildCursor) Advance(phase RebuildPhase, chainStatus ChainStatus, breakpoints int) {
	c.Phase = phase
	c.ChainStatus = chainStatus
	c.Breakpoints = breakpoints
	c.UpdatedAt = time.Now().UTC()
}

// Done 标记重建完成。
func (c *RebuildCursor) Done(chainStatus ChainStatus, breakpoints int) {
	c.Phase = PhaseDone
	c.ChainStatus = chainStatus
	c.Breakpoints = breakpoints
	c.UpdatedAt = time.Now().UTC()
}
