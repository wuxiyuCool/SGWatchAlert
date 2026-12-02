package process

import (
	"testing"

	"watchAlert/internal/models"
)

func TestRegisterConditionEvaluator_CustomTakesPrecedence(t *testing.T) {
	// 注册一个自定义 evaluator 覆盖 ">" 的默认行为
	RegisterConditionEvaluator(">", func(condition models.EvalCondition) bool {
		return false // 故意与默认相反
	})
	defer UnregisterConditionEvaluator(">")

	ec := models.EvalCondition{
		Operator:      ">",
		QueryValue:    100,
		ExpectedValue: 50,
	}
	if EvalCondition(ec) {
		t.Fatal("自定义 evaluator 应覆盖默认行为，期望 false")
	}
}

func TestUnregisterConditionEvaluator_RestoresDefault(t *testing.T) {
	RegisterConditionEvaluator("custom_op", func(condition models.EvalCondition) bool {
		return true
	})
	UnregisterConditionEvaluator("custom_op")

	ec := models.EvalCondition{Operator: "custom_op", QueryValue: 1, ExpectedValue: 2}
	if EvalCondition(ec) {
		t.Fatal("注销后自定义 evaluator 应失效，期望 false（无效 operator 返回 false）")
	}
}
