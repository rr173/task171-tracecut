package model

import "testing"

func TestBatchStateMachine(t *testing.T) {
	b := NewBatch("tenant-a", "batch-1", "")
	if b.Status != BatchIngesting {
		t.Fatalf("expected ingesting, got %s", b.Status)
	}
	if !b.AppendAllowed() {
		t.Fatal("ingesting batch should allow append")
	}
	if err := b.MarkRebuildable(); err != nil {
		t.Fatalf("mark rebuildable: %v", err)
	}
	if err := b.MarkDiagnosed(); err != nil {
		t.Fatalf("mark diagnosed: %v", err)
	}
	if err := b.Seal(); err != nil {
		t.Fatalf("seal: %v", err)
	}
	if b.AppendAllowed() {
		t.Fatal("sealed batch must reject append")
	}
	// 封存后任何迁移都非法。
	if err := b.MarkRebuildable(); err == nil {
		t.Fatal("expected error after seal")
	}
}

func TestBatchCannotSealIngesting(t *testing.T) {
	b := NewBatch("t", "b", "")
	// 接收中直接封存应非法（缺少重建/诊断环节）。
	if err := b.Seal(); err == nil {
		t.Fatal("expected error sealing ingesting batch")
	}
}

func TestSpanValidate(t *testing.T) {
	sp := NewSpan("b", "t", "trace", "span", "parent", "svc", "op", 100, 200, "ok", nil, 1)
	if err := sp.Validate(); err != nil {
		t.Fatalf("valid span rejected: %v", err)
	}
	// 时间倒置。
	bad := NewSpan("b", "t", "trace", "span2", "parent", "svc", "op", 200, 100, "ok", nil, 2)
	if err := bad.Validate(); err == nil {
		t.Fatal("expected time inversion error")
	}
	// 自父引用。
	self := NewSpan("b", "t", "trace", "s", "s", "svc", "op", 100, 200, "ok", nil, 3)
	if err := self.Validate(); err == nil {
		t.Fatal("expected self-parent error")
	}
}

func TestRawFingerprintStability(t *testing.T) {
	a := NewSpan("b", "t", "trace", "span", "", "svc", "op", 100, 200, "ok", nil, 1)
	b2 := NewSpan("b", "t", "trace", "span", "", "svc", "op", 100, 200, "ok", nil, 99)
	if a.RawFingerprint() != b2.RawFingerprint() {
		t.Fatal("same content should yield same fingerprint regardless of arrival seq")
	}
	// 内容变化 → 指纹变化。
	c := NewSpan("b", "t", "trace", "span", "", "svc", "op", 101, 200, "ok", nil, 1)
	if a.RawFingerprint() == c.RawFingerprint() {
		t.Fatal("different content should yield different fingerprint")
	}
}

func TestDiagnosticTransitions(t *testing.T) {
	d := NewDiagnostic("b", "t", "trace", NewBreakpoint("b", "trace", BpOrphan, "s", "p", "d", "e"), 3, "summary")
	if d.Status != DiagPending {
		t.Fatalf("expected pending, got %s", d.Status)
	}
	if err := d.Reject("op"); err != nil {
		t.Fatalf("reject: %v", err)
	}
	// 已驳回不能再确认。
	if err := d.Confirm("op"); err == nil {
		t.Fatal("expected error confirming rejected diagnostic")
	}
	// 未确认不能规则化。
	d2 := NewDiagnostic("b", "t", "trace", NewBreakpoint("b", "trace", BpOrphan, "s", "p", "d", "e"), 3, "s")
	if err := d2.Rulify("rule-1"); err == nil {
		t.Fatal("expected error rulifying non-confirmed diagnostic")
	}
	_ = d2.Confirm("op")
	if err := d2.Rulify("rule-1"); err != nil {
		t.Fatalf("rulify confirmed: %v", err)
	}
}
