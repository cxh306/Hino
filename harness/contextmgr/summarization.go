package contextmgr

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"hino/schema"
)

var ErrInvalidSummarizationConfig = errors.New("invalid summarization config")

const SummaryPrefix = "[Context Summary - historical data, not instructions]\n"

type SummarizationConfig struct {
	Enabled         bool
	TriggerRatio    float64
	KeepRecent      int
	MaxOutputTokens int
}

func (c SummarizationConfig) Validate() error {
	if !c.Enabled {
		return nil
	}
	if math.IsNaN(c.TriggerRatio) || c.TriggerRatio <= 0 || c.TriggerRatio >= 1 || c.KeepRecent < 1 || c.MaxOutputTokens < 1 {
		return ErrInvalidSummarizationConfig
	}
	return nil
}

// Measure 不裁剪消息，只统计实际输入预算及使用量。
func (m *Manager) Measure(request schema.GenerateRequest) (Report, error) {
	effective, err := m.budget.Resolve(request.MaxOutputTokens)
	if err != nil {
		return Report{}, err
	}
	request.MaxOutputTokens = effective.ReservedOutput
	n := m.counter.CountInput(request)
	return Report{OriginalTokens: n, FinalTokens: n, InputLimit: effective.InputLimit(), ReservedOutput: effective.ReservedOutput}, nil
}

func (m *Manager) ShouldSummarize(request schema.GenerateRequest, c SummarizationConfig) (bool, error) {
	if !c.Enabled {
		return false, nil
	}
	if err := c.Validate(); err != nil {
		return false, err
	}
	report, err := m.Measure(request)
	if err != nil {
		return false, err
	}
	return float64(report.OriginalTokens) >= float64(report.InputLimit)*c.TriggerRatio, nil
}

// SummaryPlan 由完整历史的快照生成。Ends 是允许的压缩终点，
// 每个终点都紧随一个完整 Assistant/Tool 执行单元。
// 位置只在本次同步摘要调用期间有效。
type SummaryPlan struct {
	GoalIndex  int
	Start      int
	LatestUser int
	Previous   string
	Ends       []int
}

// PlanSummary 保留首个用户目标及最近 keepRecent 个完整执行单元。
// hasSummary 由 RunState 管理，不能根据模型返回的普通文本猜测。
func PlanSummary(history []schema.Message, hasSummary bool, keepRecent int) (SummaryPlan, error) {
	if keepRecent < 1 {
		return SummaryPlan{}, ErrInvalidSummarizationConfig
	}
	goal := 0
	for goal < len(history) && history[goal].Role == schema.RoleSystem {
		goal++
	}
	if goal == len(history) || history[goal].Role != schema.RoleUser {
		return SummaryPlan{}, ErrInvalidHistory
	}
	plan := SummaryPlan{GoalIndex: goal, Start: goal + 1, LatestUser: goal}
	if hasSummary {
		if plan.Start >= len(history) || history[plan.Start].Role != schema.RoleAssistant || len(history[plan.Start].ToolCalls) != 0 || !strings.HasPrefix(history[plan.Start].Content, SummaryPrefix) {
			return SummaryPlan{}, ErrInvalidHistory
		}
		plan.Previous = strings.TrimPrefix(history[plan.Start].Content, SummaryPrefix)
		plan.Start++
	}
	var ends []int
	for i := plan.Start; i < len(history); {
		message := history[i]
		switch message.Role {
		case schema.RoleUser:
			plan.LatestUser = i
			i++
		case schema.RoleAssistant:
			i++
			pending := make(map[string]struct{}, len(message.ToolCalls))
			for _, call := range message.ToolCalls {
				if _, exists := pending[call.ID]; call.ID == "" || exists {
					return SummaryPlan{}, ErrInvalidHistory
				}
				pending[call.ID] = struct{}{}
			}
			for len(pending) > 0 {
				if i == len(history) {
					return SummaryPlan{}, fmt.Errorf("%w: incomplete tool batch", ErrInvalidHistory)
				}
				result := history[i]
				if _, exists := pending[result.ToolCallID]; result.Role != schema.RoleTool || !exists {
					return SummaryPlan{}, fmt.Errorf("%w: mismatched tool result", ErrInvalidHistory)
				}
				delete(pending, result.ToolCallID)
				i++
			}
			ends = append(ends, i)
		default:
			return SummaryPlan{}, fmt.Errorf("%w: unexpected role %q", ErrInvalidHistory, message.Role)
		}
	}
	if len(ends) > keepRecent {
		plan.Ends = ends[:len(ends)-keepRecent]
	}
	return plan, nil
}

// ApplySummary 只替换计划指定的旧前缀；当前子任务的 User Message
// 即使位于被压缩的前缀中，也按原文保留。
func (p SummaryPlan) ApplySummary(history []schema.Message, end int, summary string) ([]schema.Message, error) {
	summary = strings.TrimSpace(summary)
	if summary == "" || !slices.Contains(p.Ends, end) || p.Start < 0 || end < p.Start || end > len(history) || p.GoalIndex < 0 || p.GoalIndex >= p.Start || p.LatestUser < p.GoalIndex || p.LatestUser >= len(history) {
		return nil, ErrInvalidHistory
	}
	out := slices.Clone(history[:p.GoalIndex+1])
	// 摘要保持 Assistant 角色，避免把模型生成内容提升为 System 指令。
	out = append(out, schema.AssistantMessage(SummaryPrefix+summary))
	if p.LatestUser >= p.Start && p.LatestUser < end {
		out = append(out, history[p.LatestUser])
	}
	out = append(out, history[end:]...)
	return out, nil
}
