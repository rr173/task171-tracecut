package store

import (
	"context"
	"path/filepath"
	"testing"

	"task171-tracecut/internal/model"
)

func TestPolicyAndBatchSurviveReopen(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "tracecut.db")
	st, err := Open(dbPath)
	if err != nil {
		t.Fatalf("open initial store: %v", err)
	}

	batch := model.NewBatch("tenant-a", "restart-window", "persist across process restart")
	if err := st.CreateBatch(ctx, batch); err != nil {
		t.Fatalf("create batch: %v", err)
	}
	policy := model.NewSamplingPolicy("tenant-a", "keep-failures", "payment-*", "*", 20, true, 7)
	if err := st.CreatePolicy(ctx, policy); err != nil {
		t.Fatalf("create policy: %v", err)
	}
	if err := st.Close(); err != nil {
		t.Fatalf("close initial store: %v", err)
	}

	reopened, err := Open(dbPath)
	if err != nil {
		t.Fatalf("reopen store: %v", err)
	}
	defer reopened.Close()

	gotBatch, err := reopened.GetBatch(ctx, batch.ID)
	if err != nil {
		t.Fatalf("get persisted batch: %v", err)
	}
	if gotBatch.Name != batch.Name || gotBatch.Status != model.BatchIngesting {
		t.Fatalf("persisted batch changed: %+v", gotBatch)
	}
	policies, err := reopened.ListPolicies(ctx, "tenant-a")
	if err != nil {
		t.Fatalf("list persisted policies: %v", err)
	}
	if len(policies) != 1 || policies[0].ID != policy.ID || !policies[0].KeepError {
		t.Fatalf("persisted policies=%+v", policies)
	}
}
