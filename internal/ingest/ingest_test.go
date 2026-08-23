package ingest

import (
	"context"
	"path/filepath"
	"testing"

	"task171-tracecut/internal/model"
	"task171-tracecut/internal/store"
)

func newTestStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func TestConflictDetectionInBatch(t *testing.T) {
	st := newTestStore(t)
	svc := NewService(st)
	ctx := context.Background()
	batch := model.NewBatch("t", "b", "")
	if err := st.CreateBatch(ctx, batch); err != nil {
		t.Fatalf("create batch: %v", err)
	}
	spans := []*model.SpanInput{
		{TraceID: "tr", SpanID: "s1", Service: "svc", Operation: "op", StartUs: 100, EndUs: 200, StatusCode: "ok"},
		// 同 key 不同内容 → 冲突。
		{TraceID: "tr", SpanID: "s1", Service: "svc", Operation: "op", StartUs: 101, EndUs: 200, StatusCode: "ok"},
	}
	res, err := svc.IngestBatch(ctx, batch, spans)
	if err != nil {
		t.Fatalf("ingest: %v", err)
	}
	if res.Conflicts != 1 {
		t.Fatalf("expected 1 conflict, got %d", res.Conflicts)
	}
	// 库内唯一记录应为 conflict 状态。
	sp, err := st.GetSpan(ctx, batch.ID, "tr", "s1")
	if err != nil {
		t.Fatalf("get span: %v", err)
	}
	if sp.Status != model.SpanConflict {
		t.Fatalf("expected conflict status, got %s", sp.Status)
	}
}

func TestConflictDetectionIdempotent(t *testing.T) {
	st := newTestStore(t)
	svc := NewService(st)
	ctx := context.Background()
	batch := model.NewBatch("t", "b", "")
	if err := st.CreateBatch(ctx, batch); err != nil {
		t.Fatalf("create batch: %v", err)
	}
	in := &model.SpanInput{TraceID: "tr", SpanID: "s1", Service: "svc", Operation: "op", StartUs: 100, EndUs: 200, StatusCode: "ok"}
	if _, err := svc.IngestBatch(ctx, batch, []*model.SpanInput{in}); err != nil {
		t.Fatalf("ingest 1: %v", err)
	}
	// 内容一致重复 → 幂等，无冲突。
	res, err := svc.IngestBatch(ctx, batch, []*model.SpanInput{in})
	if err != nil {
		t.Fatalf("ingest 2: %v", err)
	}
	if res.Conflicts != 0 {
		t.Fatalf("expected 0 conflicts for identical content, got %d", res.Conflicts)
	}
}

func TestSealedBatchRejectsAppend(t *testing.T) {
	st := newTestStore(t)
	svc := NewService(st)
	ctx := context.Background()
	batch := model.NewBatch("t", "b", "")
	if err := st.CreateBatch(ctx, batch); err != nil {
		t.Fatalf("create batch: %v", err)
	}
	// 模拟封存。
	if err := batch.MarkRebuildable(); err != nil {
		t.Fatalf("mark: %v", err)
	}
	if err := batch.Seal(); err != nil {
		t.Fatalf("seal: %v", err)
	}
	if _, err := svc.IngestBatch(ctx, batch, []*model.SpanInput{
		{TraceID: "tr", SpanID: "s1", Service: "svc", Operation: "op", StartUs: 100, EndUs: 200, StatusCode: "ok"},
	}); err == nil {
		t.Fatal("expected sealed append rejection")
	}
}
