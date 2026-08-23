// Package store 提供基于 SQLite（modernc.org/sqlite，纯 Go 无 CGO）
// 的真实持久化层：建表迁移、CRUD、重建游标与封存快照。
// 所有写入均通过事务保证原子性；服务重启后重新打开同一数据库文件
// 即可恢复未完成批次与全部历史数据。
package store

import (
	"context"
	"database/sql"
	"fmt"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

// Store 是持久化层的外观，聚合全部表级仓库。
type Store struct {
	db *sql.DB

	mu sync.Mutex
}

// Open 打开（必要时创建）SQLite 数据库并执行迁移。
func Open(path string) (*Store, error) {
	dsn := path + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite %s: %w", path, err)
	}
	db.SetMaxOpenConns(1) // SQLite 单写者，串行化连接避免锁竞争
	db.SetMaxIdleConns(1)
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping sqlite: %w", err)
	}
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	return s, nil
}

// Close 关闭底层连接。
func (s *Store) Close() error { return s.db.Close() }

// DB 暴露底层连接供高级查询使用。
func (s *Store) DB() *sql.DB { return s.db }

// WithTx 在事务中执行 fn，自动回滚错误事务并提交成功事务。
func (s *Store) WithTx(ctx context.Context, fn func(tx *Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := fn(&Tx{Tx: tx}); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

// migrate 建表迁移：幂等，可重复执行。
func (s *Store) migrate() error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS batches (
			id            TEXT PRIMARY KEY,
			tenant_id     TEXT NOT NULL,
			name          TEXT NOT NULL,
			status        TEXT NOT NULL,
			description   TEXT NOT NULL DEFAULT '',
			span_count    INTEGER NOT NULL DEFAULT 0,
			trace_count   INTEGER NOT NULL DEFAULT 0,
			conflict_count INTEGER NOT NULL DEFAULT 0,
			breakpoint_count INTEGER NOT NULL DEFAULT 0,
			policy_snapshot_hash TEXT NOT NULL DEFAULT '',
			created_at    TEXT NOT NULL,
			updated_at    TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_batches_tenant ON batches(tenant_id)`,
		`CREATE INDEX IF NOT EXISTS idx_batches_status ON batches(status)`,
		`CREATE TABLE IF NOT EXISTS spans (
			id            TEXT PRIMARY KEY,
			batch_id      TEXT NOT NULL,
			tenant_id     TEXT NOT NULL,
			trace_id      TEXT NOT NULL,
			span_id       TEXT NOT NULL,
			parent_span_id TEXT NOT NULL DEFAULT '',
			service       TEXT NOT NULL,
			operation     TEXT NOT NULL,
			start_us      INTEGER NOT NULL,
			end_us        INTEGER NOT NULL,
			status_code   TEXT NOT NULL,
			attributes    TEXT NOT NULL DEFAULT '[]',
			content_hash  TEXT NOT NULL,
			span_status   TEXT NOT NULL,
			is_root       INTEGER NOT NULL DEFAULT 0,
			arrival_seq   INTEGER NOT NULL,
			ingested_at   TEXT NOT NULL
		)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS uq_spans_batch_trace_span ON spans(batch_id, trace_id, span_id)`,
		`CREATE INDEX IF NOT EXISTS idx_spans_trace ON spans(batch_id, trace_id)`,
		`CREATE TABLE IF NOT EXISTS message_links (
			id         TEXT PRIMARY KEY,
			batch_id   TEXT NOT NULL,
			tenant_id  TEXT NOT NULL,
			trace_id   TEXT NOT NULL,
			span_id    TEXT NOT NULL,
			direction  TEXT NOT NULL,
			topic      TEXT NOT NULL,
			message_id TEXT NOT NULL,
			created_at TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_mlinks_span ON message_links(batch_id, span_id)`,
		`CREATE TABLE IF NOT EXISTS policies (
			id                TEXT PRIMARY KEY,
			tenant_id         TEXT NOT NULL,
			name              TEXT NOT NULL,
			service_pattern   TEXT NOT NULL,
			operation_pattern TEXT NOT NULL,
			sample_rate       INTEGER NOT NULL,
			keep_error        INTEGER NOT NULL DEFAULT 0,
			priority          INTEGER NOT NULL DEFAULT 0,
			active            INTEGER NOT NULL DEFAULT 1,
			created_at        TEXT NOT NULL,
			updated_at        TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS rebuild_cursors (
			batch_id     TEXT NOT NULL,
			trace_id     TEXT NOT NULL,
			phase        TEXT NOT NULL,
			last_arrival INTEGER NOT NULL,
			span_count   INTEGER NOT NULL,
			chain_status TEXT NOT NULL,
			breakpoints  INTEGER NOT NULL DEFAULT 0,
			updated_at   TEXT NOT NULL,
			PRIMARY KEY (batch_id, trace_id)
		)`,
		`CREATE TABLE IF NOT EXISTS diagnostics (
			id           TEXT PRIMARY KEY,
			batch_id     TEXT NOT NULL,
			tenant_id    TEXT NOT NULL,
			trace_id     TEXT NOT NULL,
			kind         TEXT NOT NULL,
			span_id      TEXT NOT NULL DEFAULT '',
			parent_id    TEXT NOT NULL DEFAULT '',
			service      TEXT NOT NULL DEFAULT '',
			operation    TEXT NOT NULL DEFAULT '',
			severity     INTEGER NOT NULL,
			status       TEXT NOT NULL,
			summary      TEXT NOT NULL,
			evidence     TEXT NOT NULL DEFAULT '[]',
			rule_id      TEXT NOT NULL DEFAULT '',
			confirmed_by TEXT NOT NULL DEFAULT '',
			confirmed_at TEXT NOT NULL DEFAULT '',
			created_at   TEXT NOT NULL,
			updated_at   TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_diag_batch ON diagnostics(batch_id)`,
		`CREATE INDEX IF NOT EXISTS idx_diag_trace ON diagnostics(batch_id, trace_id)`,
		`CREATE TABLE IF NOT EXISTS rules (
			id                  TEXT PRIMARY KEY,
			tenant_id           TEXT NOT NULL,
			name                TEXT NOT NULL,
			kind                TEXT NOT NULL,
			service_pattern     TEXT NOT NULL,
			operation_pattern   TEXT NOT NULL,
			reason              TEXT NOT NULL,
			source_diagnostics  TEXT NOT NULL DEFAULT '[]',
			auto_classify       INTEGER NOT NULL DEFAULT 1,
			active              INTEGER NOT NULL DEFAULT 1,
			match_count         INTEGER NOT NULL DEFAULT 0,
			created_at          TEXT NOT NULL,
			updated_at          TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS breakpoints (
			id           TEXT PRIMARY KEY,
			batch_id     TEXT NOT NULL,
			trace_id     TEXT NOT NULL,
			kind         TEXT NOT NULL,
			span_id      TEXT NOT NULL DEFAULT '',
			parent_id    TEXT NOT NULL DEFAULT '',
			service      TEXT NOT NULL DEFAULT '',
			operation    TEXT NOT NULL DEFAULT '',
			detail       TEXT NOT NULL,
			expectation  TEXT NOT NULL,
			evidence_ref TEXT NOT NULL DEFAULT '',
			created_at   TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_bp_trace ON breakpoints(batch_id, trace_id)`,
		`CREATE TABLE IF NOT EXISTS seal_snapshots (
			id                 TEXT PRIMARY KEY,
			batch_id           TEXT NOT NULL,
			tenant_id          TEXT NOT NULL,
			span_count         INTEGER NOT NULL,
			span_hashes        TEXT NOT NULL,
			policies           TEXT NOT NULL DEFAULT '[]',
			diagnostics        TEXT NOT NULL DEFAULT '[]',
			breakpoint_count   INTEGER NOT NULL DEFAULT 0,
			sealed_at          TEXT NOT NULL
		)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS uq_seal_batch ON seal_snapshots(batch_id)`,
	}
	for _, stmt := range stmts {
		if _, err := s.db.Exec(stmt); err != nil {
			return fmt.Errorf("exec migrate stmt: %w", err)
		}
	}
	return nil
}

// timeLayout 统一时间存储格式。
const timeLayout = time.RFC3339Nano

// nowISO 返回 UTC 的 ISO8601 时间字符串，统一时间存储格式。
func nowISO() string { return time.Now().UTC().Format(timeLayout) }

// parseTime 解析存储的 ISO 时间字符串。
func parseTime(v string) time.Time {
	t, _ := time.Parse(time.RFC3339Nano, v)
	return t
}

// scanRowCount 读取一行 INTEGER 计数。
func scanRowCount(row *sql.Row) (int, error) {
	var n int
	if err := row.Scan(&n); err != nil {
		return 0, err
	}
	return n, nil
}
