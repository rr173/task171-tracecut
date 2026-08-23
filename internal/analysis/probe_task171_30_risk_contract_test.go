package analysis

import "testing"
import "task171-tracecut/internal/model"

func TestBug30RiskContract(t *testing.T) {
    score := NewAnalyzer().AnalyzeBatch("probe-batch", []TraceInput{{Chain: &model.Chain{TraceID: "trace-1", Status: model.ChainTruncated, Depth: 2},Breakpoints: []*model.Breakpoint{{Kind: model.BpOrphan, TraceID: "trace-1", SpanID: "child", ParentID: "missing"}}}})
    if err := score.Validate(); err != nil { t.Fatalf("score invalid: %v", err) }
    if score.TotalPoints != 26 { t.Fatalf("total points=%d, want 26", score.TotalPoints) }
    if score.Fingerprint == "" || score.Severity == "" { t.Fatalf("missing stable identity: %+v", score) }
}
