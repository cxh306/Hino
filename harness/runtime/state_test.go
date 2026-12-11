package runtime

import (
	"context"
	"errors"
	"hino/components/tool"
	"reflect"
	"testing"
	"time"

	"hino/schema"
)

func newTestRunState(t *testing.T) *RunState {
	t.Helper()

	state, err := NewRunState(
		"run_001",
		[]*schema.Message{
			schema.UserMessage("Check port 8090"),
		},
		RunBudget{
			MaxModelCalls: 5,
			MaxToolCalls:  10,
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	return state
}

func newRunningState(t *testing.T) *RunState {
	t.Helper()

	state := newTestRunState(t)

	if err := state.Start(); err != nil {
		t.Fatal(err)
	}

	return state
}

// 1. 初始状态与构造校验。
func TestNewRunState(t *testing.T) {
	state := newTestRunState(t)
	result := state.Snapshot()

	if result.RunID != "run_001" {
		t.Fatal("unexpected run id")
	}

	if result.Status != RunCreated {
		t.Fatal("expected created status")
	}

	if !result.StartedAt.IsZero() {
		t.Fatal("run has not started")
	}

	if len(result.History) != 1 {
		t.Fatal("unexpected initial history")
	}

	if result.ModelCalls != 0 || result.ToolCalls != 0 {
		t.Fatal("initial budget must be unused")
	}

	_, err := NewRunState(
		"",
		nil,
		RunBudget{MaxModelCalls: 1},
	)

	if !errors.Is(err, ErrInvalidRunID) {
		t.Fatalf("unexpected error: %v", err)
	}

	_, err = NewRunState(
		"run_002",
		nil,
		RunBudget{},
	)

	if !errors.Is(err, ErrInvalidBudget) {
		t.Fatalf("unexpected error: %v", err)
	}
}

// 2. Created -> Running。
func TestRunStateStart(t *testing.T) {
	state := newTestRunState(t)

	if err := state.Start(); err != nil {
		t.Fatal(err)
	}

	result := state.Snapshot()

	if result.Status != RunRunning {
		t.Fatal("expected running status")
	}

	if result.StartedAt.IsZero() {
		t.Fatal("missing start time")
	}

	if !result.FinishedAt.IsZero() {
		t.Fatal("run should not be finished")
	}
}

// 3. Running -> Terminal。
func TestRunStateFinish(t *testing.T) {
	tests := []struct {
		name   string
		status RunStatus
		answer string
		err    error
	}{
		{
			name:   "succeeded",
			status: RunSucceeded,
			answer: "Port 8090 is occupied",
		},
		{
			name:   "failed",
			status: RunFailed,
			err:    errors.New("model request failed"),
		},
		{
			name:   "canceled",
			status: RunCanceled,
			err:    context.Canceled,
		},
		{
			name:   "budget_exceeded",
			status: RunBudgetExceeded,
			err:    ErrModelBudgetExceeded,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			state := newRunningState(t)

			err := state.Finish(
				tt.status,
				tt.answer,
				tt.err,
			)
			if err != nil {
				t.Fatal(err)
			}

			result := state.Snapshot()

			if result.Status != tt.status {
				t.Fatal("unexpected final status")
			}

			if !result.Status.IsTerminal() {
				t.Fatal("expected terminal status")
			}

			if result.Answer != tt.answer {
				t.Fatal("unexpected answer")
			}

			if result.FinishedAt.IsZero() {
				t.Fatal("missing finish time")
			}

			if result.FinishedAt.Before(result.StartedAt) {
				t.Fatal("invalid execution duration")
			}

			if tt.err != nil {
				if result.Error != tt.err.Error() {
					t.Fatal("unexpected run error")
				}
			} else if result.Error != "" {
				t.Fatal("successful run contains error")
			}
		})
	}
}

// 4. 拒绝非法状态转换。
func TestInvalidTransition(t *testing.T) {
	state := newTestRunState(t)

	err := state.Finish(RunSucceeded, "answer", nil)

	if !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("unexpected error: %v", err)
	}

	if err := state.Start(); err != nil {
		t.Fatal(err)
	}

	err = state.Start()

	if !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("unexpected error: %v", err)
	}

	for _, status := range []RunStatus{
		RunCreated,
		RunRunning,
		RunStatus("unknown"),
	} {
		err := state.Finish(status, "", nil)

		if !errors.Is(err, ErrInvalidTransition) {
			t.Fatalf("status=%s, err=%v", status, err)
		}
	}

	if state.Status() != RunRunning {
		t.Fatal("invalid transition changed state")
	}
}

// 5. 校验终态与错误是否一致。
func TestRunStateInvalidResult(t *testing.T) {
	state := newRunningState(t)

	err := state.Finish(
		RunSucceeded,
		"answer",
		errors.New("unexpected error"),
	)

	if !errors.Is(err, ErrInvalidRunResult) {
		t.Fatalf("unexpected error: %v", err)
	}

	err = state.Finish(RunFailed, "", nil)

	if !errors.Is(err, ErrInvalidRunResult) {
		t.Fatalf("unexpected error: %v", err)
	}

	if state.Status() != RunRunning {
		t.Fatal("invalid finish changed state")
	}
}

// 6. 追加模型响应及工具消息。
func TestRunStateAppendMessages(t *testing.T) {
	state := newRunningState(t)

	assistant := schema.AssistantMessage("", nil)
	assistant.ToolCalls = []schema.ToolCall{
		{ID: "call_001", Function: schema.FunctionCall{Name: "query_port", Arguments: `{"port":8090}`}},
	}

	toolResult := tool.ExecutionResult{
		CallID:  "call_001",
		Name:    "query_port",
		Content: `{"occupied":true}`,
	}

	err := state.AppendMessages(
		assistant,
		schema.ToolMessage(toolResult.Content, toolResult.CallID, schema.WithToolName(toolResult.Name)),
	)
	if err != nil {
		t.Fatal(err)
	}

	result := state.Snapshot()

	want := []*schema.Message{
		schema.UserMessage("Check port 8090"),
		assistant,
		schema.ToolMessage(toolResult.Content, toolResult.CallID, schema.WithToolName(toolResult.Name)),
	}

	if !reflect.DeepEqual(result.History, want) {
		t.Fatalf("unexpected history: %+v", result.History)
	}
}

// 7. 记录执行步骤及调用次数。
func TestRunStateRecordStep(t *testing.T) {
	state := newRunningState(t)

	if err := state.Budget().ConsumeModelCall(); err != nil {
		t.Fatal(err)
	}

	if err := state.Budget().ConsumeToolCalls(1); err != nil {
		t.Fatal(err)
	}

	message := schema.AssistantMessage("", nil)
	message.ToolCalls = []schema.ToolCall{
		{ID: "call_001", Function: schema.FunctionCall{Name: "query_port", Arguments: `{"port":8090}`}},
	}

	step := StepRecord{
		Message:      message,
		FinishReason: schema.FinishToolCalls,
		ToolResults: []tool.ExecutionResult{
			{
				CallID:  "call_001",
				Name:    "query_port",
				Content: `{"occupied":true}`,
			},
		},
		Usage: schema.TokenUsage{
			PromptTokens:     100,
			CompletionTokens: 20,
			TotalTokens:      120,
		},
		StartedAt:  time.Now().Add(-time.Second),
		FinishedAt: time.Now(),
	}

	if err := state.RecordStep(step); err != nil {
		t.Fatal(err)
	}

	result := state.Snapshot()

	if len(result.Steps) != 1 {
		t.Fatal("expected one step")
	}

	step.Index = 1

	if !reflect.DeepEqual(result.Steps[0], step) {
		t.Fatal("unexpected step record")
	}

	if result.ModelCalls != 1 || result.ToolCalls != 1 {
		t.Fatal("unexpected call count")
	}

	if result.Usage.PromptTokens != 100 ||
		result.Usage.CompletionTokens != 20 {
		t.Fatal("unexpected usage")
	}
}

// 8. 累计多个 Step 的 Token Usage。
func TestRunStateUsage(t *testing.T) {
	state := newRunningState(t)

	usages := []schema.TokenUsage{
		{
			PromptTokens:            100,
			CompletionTokens:        20,
			TotalTokens:             120,
			PromptTokenDetails:      schema.PromptTokenDetails{CachedTokens: 10, CacheWriteTokens: 5},
			CompletionTokensDetails: schema.CompletionTokensDetails{ReasoningTokens: 3},
		},
		{
			PromptTokens:            200,
			CompletionTokens:        40,
			TotalTokens:             240,
			PromptTokenDetails:      schema.PromptTokenDetails{CachedTokens: 30, CacheWriteTokens: 10},
			CompletionTokensDetails: schema.CompletionTokensDetails{ReasoningTokens: 7},
		},
	}

	for _, usage := range usages {
		if err := state.Budget().ConsumeModelCall(); err != nil {
			t.Fatal(err)
		}

		err := state.RecordStep(
			StepRecord{Usage: usage},
		)
		if err != nil {
			t.Fatal(err)
		}
	}

	result := state.Snapshot()

	want := schema.TokenUsage{
		PromptTokens:            300,
		CompletionTokens:        60,
		TotalTokens:             360,
		PromptTokenDetails:      schema.PromptTokenDetails{CachedTokens: 40, CacheWriteTokens: 15},
		CompletionTokensDetails: schema.CompletionTokensDetails{ReasoningTokens: 10},
	}

	if !reflect.DeepEqual(result.Usage, want) {
		t.Fatalf(
			"usage=%+v, want=%+v",
			result.Usage, want,
		)
	}

	if result.Usage.TotalTokens != 360 {
		t.Fatal("unexpected total tokens")
	}

	for i, step := range result.Steps {
		if step.Index != i+1 {
			t.Fatal("incorrect step index")
		}
	}
}

// 9. 验证初始化数据和追加消息的隔离。
func TestRunStateInputIsolation(t *testing.T) {
	history := []*schema.Message{
		schema.UserMessage("original"),
	}

	state, err := NewRunState(
		"run_001",
		history,
		RunBudget{MaxModelCalls: 5},
	)
	if err != nil {
		t.Fatal(err)
	}

	history[0].Content = "modified"

	if err := state.Start(); err != nil {
		t.Fatal(err)
	}

	message := schema.AssistantMessage("", nil)
	message.ToolCalls = []schema.ToolCall{
		{ID: "call_001", Function: schema.FunctionCall{Name: "query_port"}},
	}

	if err := state.AppendMessages(message); err != nil {
		t.Fatal(err)
	}

	message.ToolCalls[0].Function.Name = "modified"

	result := state.Snapshot()

	if result.History[0].Content != "original" {
		t.Fatal("initial history was modified")
	}

	if result.History[1].ToolCalls[0].Function.Name != "query_port" {
		t.Fatal("appended message was modified")
	}
}

// 10. 验证 Step 和 Snapshot 的深拷贝。
func TestRunStateSnapshot(t *testing.T) {
	state := newRunningState(t)

	message := schema.AssistantMessage("", nil)
	message.ToolCalls = []schema.ToolCall{
		{ID: "call_001", Function: schema.FunctionCall{Name: "query_port"}},
	}

	step := StepRecord{
		Message: message,
		ToolResults: []tool.ExecutionResult{
			{
				CallID:  "call_001",
				Name:    "query_port",
				Content: "original result",
			},
		},
	}

	if err := state.RecordStep(step); err != nil {
		t.Fatal(err)
	}

	// 修改传入的 Step。
	step.Message.ToolCalls[0].Function.Name = "modified"
	step.ToolResults[0].Content = "modified"

	first := state.Snapshot()

	if first.Steps[0].Message.ToolCalls[0].Function.Name != "query_port" {
		t.Fatal("input step was not cloned")
	}

	if first.Steps[0].ToolResults[0].Content != "original result" {
		t.Fatal("input tool results were not cloned")
	}

	// 修改返回的 Snapshot。
	first.History[0].Content = "modified"
	first.Steps[0].Message.ToolCalls[0].Function.Name = "modified"
	first.Steps[0].ToolResults[0].Content = "modified"

	second := state.Snapshot()

	if second.History[0].Content != "Check port 8090" {
		t.Fatal("snapshot modified history")
	}

	if second.Steps[0].Message.ToolCalls[0].Function.Name != "query_port" {
		t.Fatal("snapshot modified tool call")
	}

	if second.Steps[0].ToolResults[0].Content != "original result" {
		t.Fatal("snapshot modified tool result")
	}
}

// 11. 终态不允许继续修改消息和执行记录。
func TestRunStateTerminal(t *testing.T) {
	state := newRunningState(t)

	if err := state.Finish(
		RunSucceeded,
		"done",
		nil,
	); err != nil {
		t.Fatal(err)
	}

	err := state.AppendMessages(
		schema.UserMessage("another task"),
	)

	if !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("unexpected error: %v", err)
	}

	err = state.RecordStep(StepRecord{})

	if !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("unexpected error: %v", err)
	}

	err = state.Start()

	if !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("unexpected error: %v", err)
	}

	err = state.Finish(
		RunFailed,
		"",
		errors.New("another error"),
	)

	if !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("unexpected error: %v", err)
	}

	if state.Status() != RunSucceeded {
		t.Fatal("terminal status was changed")
	}
}

// 12. 即使模型调用失败，调用预算也不会退还。
func TestRunStateFailedModelCall(t *testing.T) {
	state := newRunningState(t)

	if err := state.Budget().ConsumeModelCall(); err != nil {
		t.Fatal(err)
	}

	modelErr := errors.New("network unavailable")

	if err := state.Finish(
		RunFailed,
		"",
		modelErr,
	); err != nil {
		t.Fatal(err)
	}

	result := state.Snapshot()

	if result.ModelCalls != 1 {
		t.Fatal("failed model attempt must consume budget")
	}

	if len(result.Steps) != 0 {
		t.Fatal("failed model request has no response step")
	}

	if result.Status != RunFailed {
		t.Fatal("expected failed status")
	}
}
