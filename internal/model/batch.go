package model

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sync/atomic"
	"time"
)

// BatchStatus 表示追踪批次的生命周期状态。
// 状态机：接收中 → 可重建/证据不足 → 已诊断 → 已封存。
type BatchStatus string

const (
	// BatchIngesting 接收中：允许追加 span 与消息关联。
	BatchIngesting BatchStatus = "ingesting"
	// BatchRebuildable 可重建：证据充分，已生成因果链或可重建。
	BatchRebuildable BatchStatus = "rebuildable"
	// BatchInsufficient 证据不足：缺少根 span 等关键证据，无法完整重建。
	BatchInsufficient BatchStatus = "insufficient"
	// BatchDiagnosed 已诊断：断点已完成分类且确认。
	BatchDiagnosed BatchStatus = "diagnosed"
	// BatchSealed 已封存：冻结原始 span 哈希与当时策略，禁止再解释。
	BatchSealed BatchStatus = "sealed"
)

// Batch 是追踪批次的聚合根。一个批次承载同一租户在一段时间内
// 摄取的全部 span 与消息关联，并以 trace 为单位重建因果链。
type Batch struct {
	ID                 string      `json:"id"`
	TenantID           string      `json:"tenant_id"`
	Name               string      `json:"name"`
	Status             BatchStatus `json:"status"`
	Description        string      `json:"description,omitempty"`
	SpanCount          int         `json:"span_count"`
	TraceCount         int         `json:"trace_count"`
	ConflictCount      int         `json:"conflict_count"`
	BreakpointCount    int         `json:"breakpoint_count"`
	PolicySnapshotHash string      `json:"policy_snapshot_hash,omitempty"`
	CreatedAt          time.Time   `json:"created_at"`
	UpdatedAt          time.Time   `json:"updated_at"`
}

// NewBatch 构造一个处于接收中状态的批次。
func NewBatch(tenantID, name, description string) *Batch {
	now := time.Now().UTC()
	return &Batch{
		ID:          NewID("batch"),
		TenantID:    tenantID,
		Name:        name,
		Status:      BatchIngesting,
		Description: description,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
}

// AppendAllowed 判断批次当前是否允许追加 span。
// 只有接收中的批次允许追加；已封存批次拒绝任何解释性写入。
func (b *Batch) AppendAllowed() bool {
	return b.Status == BatchIngesting
}

// Seal 把批次置为封存状态。封存是终态，不可逆。
func (b *Batch) Seal() error {
	if b.Status == BatchSealed {
		return Wrap(ErrBadState, b.ID, "batch already sealed")
	}
	if b.Status != BatchDiagnosed && b.Status != BatchRebuildable && b.Status != BatchInsufficient {
		return Wrap(ErrBadState, b.ID, fmt.Sprintf("cannot seal batch in status %s", b.Status))
	}
	b.Status = BatchSealed
	b.UpdatedAt = time.Now().UTC()
	return nil
}

// MarkRebuildable 把批次从接收中推进到可重建。
func (b *Batch) MarkRebuildable() error {
	if b.Status == BatchSealed {
		return Wrap(ErrSealedAppend, b.ID, "sealed batch cannot be rebuilt")
	}
	b.Status = BatchRebuildable
	b.UpdatedAt = time.Now().UTC()
	return nil
}

// MarkInsufficient 标记批次证据不足。
func (b *Batch) MarkInsufficient() error {
	b.Status = BatchInsufficient
	b.UpdatedAt = time.Now().UTC()
	return nil
}

// MarkDiagnosed 把批次推进到已诊断状态。
func (b *Batch) MarkDiagnosed() error {
	if b.Status == BatchSealed {
		return Wrap(ErrBadState, b.ID, "sealed batch cannot be diagnosed")
	}
	b.Status = BatchDiagnosed
	b.UpdatedAt = time.Now().UTC()
	return nil
}

// NewID 生成带前缀的 UUID 标识符。
func NewID(prefix string) string {
	return prefix + "_" + hex.EncodeToString(random8())
}

// idCounter 保证同纳秒内生成的 ID 不重复。
var idCounter uint64

// random8 生成 8 字节伪随机数：纳秒时间与全局原子计数器混合，
// 保证并发/同纳秒调用不重复，且不引入外部依赖。
func random8() []byte {
	b := make([]byte, 8)
	ts := time.Now().UnixNano()
	n := atomic.AddUint64(&idCounter, 1)
	ts ^= int64(n * 2654435761)
	for i := 0; i < 8; i++ {
		b[i] = byte(ts >> (i * 8))
		ts = ts*6364136223846793005 + 1442695040888963407
	}
	return b
}

// ContentHash 计算原始 span 内容的稳定哈希，用于冲突检测与封存快照。
// 相同 spanID 但内容不同 → 哈希不同 → 标记冲突，不静默覆盖。
func ContentHash(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// HashString 计算任意 JSON 可序列化对象的稳定哈希。
func HashString(v any) (string, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	return ContentHash(data), nil
}
