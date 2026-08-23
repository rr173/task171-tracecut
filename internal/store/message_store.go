package store

import (
	"context"
	"database/sql"
	"fmt"

	"task171-tracecut/internal/model"
)

// CreateMessageLink 持久化一条消息传播关联。
func (s *Store) CreateMessageLink(ctx context.Context, m *model.MessageLink) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO message_links (id, batch_id, tenant_id, trace_id, span_id, direction, topic, message_id, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		m.ID, m.BatchID, m.TenantID, m.TraceID, m.SpanID, string(m.Direction),
		m.Topic, m.MessageID, m.CreatedAt.Format(timeLayout))
	return err
}

// ListMessageLinksBySpan 列出关联到某 span 的消息关联。
func (s *Store) ListMessageLinksBySpan(ctx context.Context, batchID, spanID string) ([]*model.MessageLink, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, batch_id, tenant_id, trace_id, span_id, direction, topic, message_id, created_at
		 FROM message_links WHERE batch_id=? AND span_id=? ORDER BY created_at`,
		batchID, spanID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanMessageLinks(rows)
}

// ListConsumedLinksByTopic 按 (topic, message_id) 反查消费关联，
// 用于跨 trace 的消息关联诊断（生产者/消费者配对）。
func (s *Store) ListConsumedLinksByTopic(ctx context.Context, topic, messageID string) ([]*model.MessageLink, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, batch_id, tenant_id, trace_id, span_id, direction, topic, message_id, created_at
		 FROM message_links WHERE topic=? AND message_id=? AND direction='consumed' ORDER BY created_at`,
		topic, messageID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanMessageLinks(rows)
}

// QueryConsumedByTrace 按批次+trace 返回全部消费类消息关联（传播缺失诊断用）。
func (s *Store) QueryConsumedByTrace(ctx context.Context, batchID, traceID string) []*model.MessageLink {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, batch_id, tenant_id, trace_id, span_id, direction, topic, message_id, created_at
		 FROM message_links WHERE batch_id=? AND trace_id=? AND direction='consumed' ORDER BY created_at`,
		batchID, traceID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	out := make([]*model.MessageLink, 0)
	for rows.Next() {
		var (
			m       model.MessageLink
			dir, at string
		)
		if err := rows.Scan(&m.ID, &m.BatchID, &m.TenantID, &m.TraceID, &m.SpanID,
			&dir, &m.Topic, &m.MessageID, &at); err != nil {
			return out
		}
		m.Direction = model.MessageDirection(dir)
		m.CreatedAt = parseTime(at)
		out = append(out, &m)
	}
	return out
}

// CountMessageLinks 统计批次内消息关联数。
func (s *Store) CountMessageLinks(ctx context.Context, batchID string) (int, error) {
	return scanRowCount(s.db.QueryRowContext(ctx,
		`SELECT COUNT(1) FROM message_links WHERE batch_id=?`, batchID))
}

func scanMessageLinks(rows *sql.Rows) ([]*model.MessageLink, error) {
	out := make([]*model.MessageLink, 0)
	for rows.Next() {
		var (
			m           model.MessageLink
			dir, at     string
		)
		if err := rows.Scan(&m.ID, &m.BatchID, &m.TenantID, &m.TraceID, &m.SpanID,
			&dir, &m.Topic, &m.MessageID, &at); err != nil {
			return nil, fmt.Errorf("scan message link: %w", err)
		}
		m.Direction = model.MessageDirection(dir)
		m.CreatedAt = parseTime(at)
		out = append(out, &m)
	}
	return out, rows.Err()
}
