package eval

import (
	"fmt"
	"sync"

	"watchAlert/alert/process"
	"watchAlert/internal/ctx"
	"watchAlert/internal/models"
	"watchAlert/pkg/provider"

	"github.com/zeromicro/go-zero/core/logc"
)

// inSQLDebounceState 阶段一使用内存实现的连续命中计数器。
// 达到阈值后计数保持在阈值（持续命中持续触发），直到未命中时 Reset 清零。
// 重启后计数丢失可接受（D4 已确认）。
type inSQLDebounceState struct {
	mu     sync.Mutex
	counts map[string]int
}

// Hit 记录一次命中，required<=1 时立即触发。
func (d *inSQLDebounceState) Hit(fingerprint string, required int) bool {
	if required <= 1 {
		return true
	}

	d.mu.Lock()
	defer d.mu.Unlock()
	if d.counts == nil {
		d.counts = make(map[string]int)
	}

	d.counts[fingerprint]++
	if d.counts[fingerprint] >= required {
		d.counts[fingerprint] = required
		return true
	}
	return false
}

// Reset 清除指定指纹的命中计数。
func (d *inSQLDebounceState) Reset(fingerprint string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.counts, fingerprint)
}

// evalInSQLCondition 解析规则表达式并求值。
func evalInSQLCondition(expr string, value float64) bool {
	operator, expected, err := process.ProcessRuleExpr(expr)
	if err != nil {
		return false
	}
	return process.EvalCondition(models.EvalCondition{
		Operator:      operator,
		QueryValue:    value,
		ExpectedValue: expected,
	})
}

// inSQLDebounce 包级内存防抖状态。阶段一实现，进程重启后计数丢失可接受（D4 已确认）。
var inSQLDebounce = &inSQLDebounceState{counts: map[string]int{}}

// insql InSQL 数据源评估入口。只读取 provider.Query，不执行任何写操作。
func insql(c *ctx.Context, datasourceId, _ string, rule models.AlertRule) []string {
	client, err := getInSQLProvider(c, datasourceId)
	if err != nil {
		logc.Errorf(c.Ctx, "获取InSQL数据源失败, 规则ID: %s, 规则名称: %s, 数据源ID: %s, 错误: %v", rule.RuleId, rule.RuleName, datasourceId, err)
		return nil
	}

	series, err := queryInSQL(c, client, rule)
	if err != nil {
		logc.Errorf(c.Ctx, "InSQL查询失败, 规则ID: %s, 规则名称: %s, 数据源ID: %s, TagName: %s, 错误: %v", rule.RuleId, rule.RuleName, datasourceId, rule.InSQLConfig.TagName, err)
		return nil
	}
	if len(series) == 0 {
		return nil
	}

	rules := compileInSQLRules(c, rule)
	if len(rules) == 0 {
		return nil
	}

	cachedEvents := getAlertEvents(c, rule)
	externalLabels := client.GetExternalLabels()
	curFingerprints := make([]string, 0, len(series))
	activeFingerprints := make(map[string]struct{}, len(series))

	for _, s := range series {
		metricLabels := cloneLabels(s.GetMetric())
		triggered := make([]triggeredInSQLRule, 0, len(rules))

		for _, r := range rules {
			fingerprint := generateInSQLFingerprint(rule, metricLabels, r.Severity)

			if !evalInSQLCondition(r.Expr, s.Value) {
				inSQLDebounce.Reset(fingerprint)
				updateInSQLRecoveryValue(c, cachedEvents, fingerprint, s.Value)
				continue
			}

			if !inSQLDebounce.Hit(fingerprint, rule.InSQLConfig.DebounceCount) {
				continue
			}
			triggered = append(triggered, triggeredInSQLRule{rule: r, fingerprint: fingerprint})
		}

		if len(triggered) == 0 {
			continue
		}

		// 与 metrics.go 一致：仅依据本次命中规则中的最高优先级抑制低优先级规则。
		highestPriority := getPriorityValue(triggered[0].rule.Severity)
		for _, tr := range triggered {
			event := buildInSQLAlertEvent(rule, datasourceId, externalLabels, cachedEvents, tr.fingerprint, metricLabels, s.Value, tr.rule)
			if status := metricEventStatus(cachedEvents[tr.fingerprint], tr.rule, highestPriority); status != "" {
				process.PushEventToFaultCenterWithStatus(c, &event, status)
			} else {
				process.PushEventToFaultCenter(c, &event)
			}
			cachedEvents[tr.fingerprint] = &event

			if _, exists := activeFingerprints[tr.fingerprint]; !exists {
				activeFingerprints[tr.fingerprint] = struct{}{}
				curFingerprints = append(curFingerprints, tr.fingerprint)
			}
		}
	}

	return curFingerprints
}

// triggeredInSQLRule 记录本次评估中通过防抖的命中规则及其事件指纹。
type triggeredInSQLRule struct {
	rule        compiledRule
	fingerprint string
}

// getInSQLProvider 获取并断言指定数据源的 InSQL 客户端。
// NewInSQLClient 返回的是 *InSQLProvider，因此断言指针类型。
func getInSQLProvider(c *ctx.Context, datasourceId string) (*provider.InSQLProvider, error) {
	cli, err := c.Redis.ProviderPools().GetClient(datasourceId)
	if err != nil {
		return nil, fmt.Errorf("获取数据源客户端失败: %w", err)
	}

	client, ok := cli.(*provider.InSQLProvider)
	if !ok {
		return nil, fmt.Errorf("数据源客户端类型错误, 类型: %T", cli)
	}
	return client, nil
}

// queryInSQL 执行 InSQL 查询并做结果数量保护。
// TagName 为空时 provider.Query 内部会回退到数据源配置的默认测点。
func queryInSQL(c *ctx.Context, client *provider.InSQLProvider, rule models.AlertRule) ([]provider.Metrics, error) {
	series, err := client.Query(rule.InSQLConfig.TagName)
	if err != nil {
		return nil, err
	}

	if len(series) > maxSeriesPerQuery {
		logc.Errorf(c.Ctx, "InSQL查询结果过多，可能影响性能，仅提取前 %d 个数据点，规则ID: %s, 规则名称: %s, 结果数量: %d", maxSeriesPerQuery, rule.RuleId, rule.RuleName, len(series))
		series = series[:maxSeriesPerQuery]
	}
	return series, nil
}

// compileInSQLRules 按优先级排序并预解析规则表达式。
func compileInSQLRules(c *ctx.Context, rule models.AlertRule) []compiledRule {
	sortedRules := sortRulesByPriority(rule.InSQLConfig.Rules)
	compiled := make([]compiledRule, 0, len(sortedRules))
	for _, r := range sortedRules {
		operator, expectedValue, err := process.ProcessRuleExpr(r.Expr)
		if err != nil {
			logc.Errorf(c.Ctx, "处理InSQL规则表达式失败, 规则ID: %s, 规则名称: %s, 表达式: %s, 错误: %v", rule.RuleId, rule.RuleName, r.Expr, err)
			continue
		}
		compiled = append(compiled, compiledRule{
			Rules:         r,
			operator:      operator,
			expectedValue: expectedValue,
		})
	}
	return compiled
}

// generateInSQLFingerprint 基于测点标签与规则信息生成事件指纹，追加 severity 区分不同级别。
// 复用 metrics.go 的同名指纹逻辑，但不引入 Prometheus 专用字段。
func generateInSQLFingerprint(rule models.AlertRule, metricLabels map[string]interface{}, severity string) string {
	fingerprintLabels := cloneLabels(metricLabels)
	fingerprintLabels["rule_id"] = rule.RuleId
	fingerprintLabels["rule_name"] = rule.RuleName
	fingerprintLabels["severity"] = severity
	return provider.Metrics{Labels: fingerprintLabels}.GetFingerprint()
}

// buildInSQLAlertEvent 基于命中的 InSQL 规则构建告警事件。
// 不设置 Prometheus 专有的 PromQL/Annotations/ForDuration 字段。
func buildInSQLAlertEvent(
	rule models.AlertRule,
	datasourceId string,
	externalLabels map[string]interface{},
	cachedEvents map[string]*models.AlertCurEvent,
	fingerprint string,
	metricLabels map[string]interface{},
	value float64,
	r compiledRule,
) models.AlertCurEvent {
	event := process.BuildEvent(rule, func() map[string]interface{} {
		labels := cloneLabels(metricLabels)
		labels["rule_name"] = rule.RuleName
		labels["fingerprint"] = fingerprint
		labels["severity"] = r.Severity
		labels["value"] = value
		for key, labelValue := range externalLabels {
			labels[key] = labelValue
		}
		for key, labelValue := range rule.ExternalLabels {
			labels[key] = labelValue
		}
		if cachedEvent, exists := cachedEvents[fingerprint]; exists && cachedEvent.Labels["first_value"] != nil {
			labels["first_value"] = cachedEvent.Labels["first_value"]
		} else {
			labels["first_value"] = value
		}
		return labels
	})
	event.DatasourceId = datasourceId
	event.Fingerprint = fingerprint
	event.Severity = r.Severity
	event.SearchQL = fmt.Sprintf("TagName=%s %s %v", rule.InSQLConfig.TagName, r.operator, r.expectedValue)
	event.Status = models.StatePreAlert
	return event
}

// updateInSQLRecoveryValue 为未命中规则对应的历史事件更新恢复前最后观测值。
func updateInSQLRecoveryValue(c *ctx.Context, cachedEvents map[string]*models.AlertCurEvent, fingerprint string, value float64) {
	event, exists := cachedEvents[fingerprint]
	if !exists || event.IsRecovered || event.Status == models.StateRecovered {
		return
	}
	if event.Labels == nil {
		event.Labels = make(map[string]interface{})
	}
	event.Labels["value"] = value
	process.PushEventToFaultCenter(c, event)
}
