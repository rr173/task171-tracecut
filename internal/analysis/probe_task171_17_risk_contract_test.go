package analysis

import "testing"
import "task171-tracecut/internal/model"

func TestBug17RiskContract(t *testing.T) {
    score := NewAnalyzer().AnalyzeBatch("probe-batch", []TraceInput{{Chain: &model.Chain{TraceID: "trace-1", Status: model.ChainTruncated, Depth: 2},Breakpoints: []*model.Breakpoint{{Kind: model.BpPropagationMissing, TraceID: "trace-1", SpanID: "consumer"}}}})
    if err := score.Validate(); err != nil { t.Fatalf("score invalid: %v", err) }
    if score.TotalPoints != 35 { t.Fatalf("total points=%d, want 35", score.TotalPoints) }
    if score.Fingerprint == "" || score.Severity == "" { t.Fatalf("missing stable identity: %+v", score) }
}
