package policy

import (
	"testing"

	"task171-tracecut/internal/model"
)

func TestPolicyMatches(t *testing.T) {
	p := model.NewSamplingPolicy("t", "keep-err", "payment-*", "*", 100, true, 10)
	if !p.Matches("payment-svc", "charge") {
		t.Fatal("expected match")
	}
	if p.Matches("checkout-svc", "charge") {
		t.Fatal("expected no match")
	}
	// 操作模式也参与匹配。
	p2 := model.NewSamplingPolicy("t", "op-match", "*", "charge.*", 100, true, 10)
	if !p2.Matches("any-svc", "charge.main") {
		t.Fatal("expected operation pattern match")
	}
	if p2.Matches("any-svc", "refund") {
		t.Fatal("expected operation pattern mismatch")
	}
}

func TestShouldKeepErrorRetention(t *testing.T) {
	p := model.NewSamplingPolicy("t", "keep-err", "payment-*", "*", 0, true, 10)
	// KeepError 优先于采样率：错误必保留。
	if !p.ShouldKeep("trace", "span-err", true) {
		t.Fatal("error span must be kept when KeepError enabled")
	}
	// 采样率 0 且非错误 → 丢弃。
	if p.ShouldKeep("trace", "span-ok", false) {
		t.Fatal("non-error span should be dropped at sample rate 0")
	}
}

func TestShouldKeepStableSampling(t *testing.T) {
	p := model.NewSamplingPolicy("t", "half", "*", "*", 50, false, 1)
	// 相同 key 的采样决策必须可复现。
	a1 := p.ShouldKeep("trace-1", "span-1", false)
	a2 := p.ShouldKeep("trace-1", "span-1", false)
	if a1 != a2 {
		t.Fatal("sampling decision must be stable for the same key")
	}
	// 全保留。
	full := model.NewSamplingPolicy("t", "full", "*", "*", 100, false, 1)
	if !full.ShouldKeep("trace", "span", false) {
		t.Fatal("sample rate 100 must keep everything")
	}
}
