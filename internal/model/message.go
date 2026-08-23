package model

import (
	"fmt"
	"time"
)

// MessageDirection 表示消息传播关联的方向：生产或消费。
type MessageDirection string

const (
	// MessageProduced 生产者：当前 span 向主题写入消息。
	MessageProduced MessageDirection = "produced"
	// MessageConsumed 消费者：当前 span 从主题读取消息。
	MessageConsumed MessageDirection = "consumed"
)

// MessageLink 把 span 与消息关联起来，是跨服务传播上下文的核心证据。
// 若消费方 span 未携带传播上下文（无 parent），但存在消费关联，
// 诊断模块将判定为传播缺失断点。
type MessageLink struct {
	ID        string           `json:"id"`
	BatchID   string           `json:"batch_id"`
	TenantID  string           `json:"tenant_id"`
	TraceID   string           `json:"trace_id"`
	SpanID    string           `json:"span_id"`
	Direction MessageDirection `json:"direction"`
	Topic     string           `json:"topic"`
	MessageID string           `json:"message_id"`
	CreatedAt time.Time        `json:"created_at"`
}

// NewMessageLink 构造一条消息传播关联。
func NewMessageLink(batchID, tenantID, traceID, spanID string, dir MessageDirection, topic, messageID string) *MessageLink {
	return &MessageLink{
		ID:        NewID("mlink"),
		BatchID:   batchID,
		TenantID:  tenantID,
		TraceID:   traceID,
		SpanID:    spanID,
		Direction: dir,
		Topic:     topic,
		MessageID: messageID,
		CreatedAt: time.Now().UTC(),
	}
}

// Validate 校验消息关联的基本字段。
func (m *MessageLink) Validate() error {
	if m.TraceID == "" || m.SpanID == "" {
		return Wrap(ErrInvalidInput, m.ID, "trace_id and span_id are required")
	}
	if m.Topic == "" || m.MessageID == "" {
		return Wrap(ErrInvalidInput, m.ID, "topic and message_id are required")
	}
	if m.Direction != MessageProduced && m.Direction != MessageConsumed {
		return Wrap(ErrInvalidInput, m.ID, fmt.Sprintf("invalid direction %q", m.Direction))
	}
	return nil
}
