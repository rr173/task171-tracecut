package rebuild

import (
	"testing"

	"task171-tracecut/internal/model"
)

func mkSpan(id, parent string) *model.Span {
	return &model.Span{
		TraceID: "trace", SpanID: id, ParentSpanID: parent,
		Service: "svc", Operation: "op",
		StartUs: 100, EndUs: 200, StatusCode: "ok",
		ArrivalSeq: 1,
	}
}

func TestDetectCycle(t *testing.T) {
	// a → b → c → b 形成环。
	spans := []*model.Span{mkSpan("a", ""), mkSpan("b", "a"), mkSpan("c", "b"), mkSpan("b2", "c")}
	// 构造真实环：c 的父是 b，b2 的父是 c 但 b2.SpanID 不同；这里需要 b2 的 SpanID 是 "b"。
	spans[3].SpanID = "b" // 与 b 同名 → b → c → b 环
	cycle := DetectCycle(spans)
	if len(cycle) == 0 {
		t.Fatal("expected cycle detected")
	}
}

func TestDetectNoCycle(t *testing.T) {
	spans := []*model.Span{mkSpan("a", ""), mkSpan("b", "a"), mkSpan("c", "b")}
	if cycle := DetectCycle(spans); len(cycle) != 0 {
		t.Fatalf("expected no cycle, got %v", cycle)
	}
}

func TestValidateTreeShape(t *testing.T) {
	a := mkSpan("a", "")
	b := mkSpan("b", "a")
	c := mkSpan("c", "a")
	problems := ValidateTreeShape([]*model.Span{a, b, c})
	if len(problems) != 0 {
		t.Fatalf("expected no problems, got %v", problems)
	}
	// 相互为父。
	m1 := mkSpan("m1", "m2")
	m2 := mkSpan("m2", "m1")
	problems = ValidateTreeShape([]*model.Span{m1, m2})
	found := false
	for _, p := range problems {
		if len(p) > 0 {
			found = true
		}
	}
	if !found {
		t.Fatal("expected mutual parent problem")
	}
}

func TestBuildEdges(t *testing.T) {
	spans := []*model.Span{mkSpan("a", ""), mkSpan("b", "a"), mkSpan("c", "a")}
	edges := BuildEdges(spans, nil)
	if len(edges) != 2 {
		t.Fatalf("expected 2 edges, got %d", len(edges))
	}
}
