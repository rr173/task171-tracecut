package diagnose

import (
	"context"
	"testing"

	"task171-tracecut/internal/model"
	"task171-tracecut/internal/rules"
	"task171-tracecut/internal/store"
)

func TestRulifiedDiagnosticMatchesSameBreakpointAgain(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(t.TempDir() + "/tracecut.db")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	batch := model.NewBatch("tenant-a", "rule-recurrence", "rule recurrence test")
	if err := st.CreateBatch(ctx, batch); err != nil {
		t.Fatalf("create batch: %v", err)
	}
	bp := model.NewBreakpoint(batch.ID, "trace-1", model.BpPropagationMissing,
		"consumer", "", "consumer has no propagated parent", "consumer must receive trace context")
	bp.Service = "inventory-svc"
	bp.Operation = "consume"
	diagnostic := NewClassifier().Classify(batch, "trace-1", bp)
	if err := st.CreateDiagnostic(ctx, diagnostic); err != nil {
		t.Fatalf("create diagnostic: %v", err)
	}

	svc := NewService(st)
	if _, err := svc.Confirm(ctx, diagnostic.ID, "engineer"); err != nil {
		t.Fatalf("confirm diagnostic: %v", err)
	}
	rule, _, err := svc.Rulify(ctx, diagnostic.ID, "missing-context", "known producer omission")
	if err != nil {
		t.Fatalf("rulify diagnostic: %v", err)
	}
	matched, err := rules.NewService(st).MatchAutoClassify(ctx, "tenant-a", &model.Breakpoint{
		Kind: model.BpPropagationMissing, Service: "inventory-svc", Operation: "consume",
	})
	if err != nil {
		t.Fatalf("match rule: %v", err)
	}
	if matched == nil || matched.ID != rule.ID {
		t.Fatalf("same breakpoint was not auto-classified: %+v", matched)
	}
}
