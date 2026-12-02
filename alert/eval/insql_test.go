package eval

import (
	"testing"

	"watchAlert/alert/process"
	"watchAlert/internal/models"
)

// TestInSQLDebounce_CountReached 验证连续命中达到 DebounceCount 才触发。
func TestInSQLDebounce_CountReached(t *testing.T) {
	d := &inSQLDebounceState{counts: map[string]int{}}
	const fingerprint = "tag=reactor.temp"

	if d.Hit(fingerprint, 2) {
		t.Fatalf("第 1 次命中不应触发，DebounceCount=2")
	}
	if !d.Hit(fingerprint, 2) {
		t.Fatalf("第 2 次命中应触发，DebounceCount=2")
	}
}

// TestInSQLDebounce_ResetOnMiss 验证未命中清零计数，避免跨间隔的命中被误累计。
func TestInSQLDebounce_ResetOnMiss(t *testing.T) {
	d := &inSQLDebounceState{counts: map[string]int{}}
	const fingerprint = "tag=reactor.pressure"

	if d.Hit(fingerprint, 2) {
		t.Fatalf("第 1 次命中不应触发")
	}
	d.Reset(fingerprint)
	if d.Hit(fingerprint, 2) {
		t.Fatalf("Reset 后仅命中 1 次不应触发")
	}
	if !d.Hit(fingerprint, 2) {
		t.Fatalf("Reset 后连续命中 2 次应触发")
	}
}

// TestInSQLEvalCondition 验证表达式求值与底层 process.EvalCondition 行为一致。
func TestInSQLEvalCondition(t *testing.T) {
	if !evalInSQLCondition("> 2500", 2600) {
		t.Fatalf("evalInSQLCondition: > 2500 对 2600 应为 true")
	}
	if evalInSQLCondition("> 2500", 2400) {
		t.Fatalf("evalInSQLCondition: > 2500 对 2400 应为 false")
	}

	if !process.EvalCondition(models.EvalCondition{Operator: ">", QueryValue: 2600, ExpectedValue: 2500}) {
		t.Fatalf("EvalCondition: > 2500 对 2600 应为 true")
	}
	if process.EvalCondition(models.EvalCondition{Operator: ">", QueryValue: 2400, ExpectedValue: 2500}) {
		t.Fatalf("EvalCondition: > 2500 对 2400 应为 false")
	}
}
