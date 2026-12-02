package process

import (
	"context"
	"fmt"
	"sync"

	"github.com/zeromicro/go-zero/core/logc"
	"watchAlert/internal/models"
)

type ConditionEvaluator func(condition models.EvalCondition) bool

// customEvaluators 阶段二判定插件入口：自定义 evaluator 可覆盖内置操作符。
var (
	customEvaluatorsMu sync.RWMutex
	customEvaluators   = make(map[string]ConditionEvaluator)
)

// RegisterConditionEvaluator 注册自定义判定器（阶段二 ADTK/PyOD 插件入口）。
// 同名会覆盖内置 EvalOperators 行为，Unregister 后恢复默认。
func RegisterConditionEvaluator(operator string, fn ConditionEvaluator) {
	customEvaluatorsMu.Lock()
	defer customEvaluatorsMu.Unlock()
	customEvaluators[operator] = fn
}

// UnregisterConditionEvaluator 注销自定义判定器，恢复内置行为。
func UnregisterConditionEvaluator(operator string) {
	customEvaluatorsMu.Lock()
	defer customEvaluatorsMu.Unlock()
	delete(customEvaluators, operator)
}

var EvalOperators = map[string]ConditionEvaluator{
	">": func(condition models.EvalCondition) bool {
		return condition.QueryValue > condition.ExpectedValue
	},
	">=": func(condition models.EvalCondition) bool {
		return condition.QueryValue >= condition.ExpectedValue
	},
	"<": func(condition models.EvalCondition) bool {
		return condition.QueryValue < condition.ExpectedValue
	},
	"<=": func(condition models.EvalCondition) bool {
		return condition.QueryValue <= condition.ExpectedValue
	},
	"==": func(condition models.EvalCondition) bool {
		return condition.QueryValue == condition.ExpectedValue
	},
	"!=": func(condition models.EvalCondition) bool {
		return condition.QueryValue != condition.ExpectedValue
	},
}

// EvalCondition 评估告警条件
func EvalCondition(ec models.EvalCondition) bool {
	// 自定义判定器优先（阶段二插件入口）
	customEvaluatorsMu.RLock()
	customFn, customOK := customEvaluators[ec.Operator]
	customEvaluatorsMu.RUnlock()
	if customOK {
		return customFn(ec)
	}

	evaluator, ok := EvalOperators[ec.Operator]
	if !ok {
		logc.Error(context.Background(), fmt.Sprintf("无效的评估条件, Operator: %s, ExpectedValue: %v", ec.Operator, ec.ExpectedValue))
		return false
	}

	return evaluator(ec)
}
