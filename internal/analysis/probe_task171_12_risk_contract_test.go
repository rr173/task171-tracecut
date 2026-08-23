package analysis

import "testing"
import "task171-tracecut/internal/model"

func TestBug12RiskContract(t *testing.T) {
    score := NewAnalyzer().AnalyzeBatch("probe-batch", []TraceInput{{Chain: &model.Chain{TraceID: "trace-1", Status: model.ChainTruncated, Depth: 2},Breakpoints: []*model.Breakpoint{{Kind: model.BpSamplingViolation, TraceID: "trace-1", SpanID: "root", ParentID: "child"}}}})
    if err := score.Validate(); err != nil { t.Fatalf("score invalid: %v", err) }
    if score.TotalPoints != 38 { t.Fatalf("total points=%d, want 38", score.TotalPoints) }
    if score.Fingerprint == "" || score.Severity == "" { t.Fatalf("missing stable identity: %+v", score) }
}
