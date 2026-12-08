package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"hino/components/tool"
	"hino/framework/graph"
	"hino/schema"
)

type dagTestPrompt struct {
	TaskID       string                   `json:"task_id"`
	Goal         string                   `json:"goal"`
	Dependencies map[string]DAGTaskResult `json:"dependencies"`
}

type dagTestModel struct {
	planJSON string

	taskHandler func(
		context.Context,
		dagTestPrompt,
		schema.GenerateRequest,
	) (*schema.GenerateResponse, error)

	verificationFailed bool

	calls atomic.Int32
}

func dagStopResponse(
	answer string,
) *schema.GenerateResponse {
	return &schema.GenerateResponse{
		Message:      schema.AssistantMessage(answer),
		FinishReason: schema.FinishStop,
		Usage: schema.TokenUsage{
			InputTokens:  10,
			OutputTokens: 2,
		},
	}
}

func (m *dagTestModel) Generate(
	ctx context.Context,
	request schema.GenerateRequest,
) (*schema.GenerateResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	m.calls.Add(1)

	// Planning 和 Verification。
	if request.ResponseFormat != nil {
		if request.ResponseFormat.Name == "dag_plan" {
			return dagStopResponse(m.planJSON), nil
		}

		if m.verificationFailed {
			return dagStopResponse(
				`{"passed":false,"feedback":"证据不足"}`,
			), nil
		}

		return dagStopResponse(
			`{"passed":true,"feedback":"验证通过"}`,
		), nil
	}

	// 根据 TaskID 路由，而不是根据固定响应队列。
	for _, message := range request.History {
		if message.Role != schema.RoleUser {
			continue
		}

		var prompt dagTestPrompt

		if err := json.Unmarshal(
			[]byte(message.Content),
			&prompt,
		); err != nil {
			continue
		}

		if prompt.TaskID == "" {
			continue
		}

		if m.taskHandler != nil {
			return m.taskHandler(
				ctx,
				prompt,
				request,
			)
		}

		return dagStopResponse(
			prompt.TaskID + " completed",
		), nil
	}

	// Synthesis。
	return dagStopResponse("port conflict"), nil
}

func newDAGIntegrationPlan() DAGPlan {
	return DAGPlan{
		Tasks: []DAGTask{
			{
				ID:        "A",
				Goal:      "读取配置",
				DependsOn: []string{},
			},
			{
				ID:        "B",
				Goal:      "读取日志",
				DependsOn: []string{},
			},
			{
				ID:        "C",
				Goal:      "综合诊断",
				DependsOn: []string{"A", "B"},
			},
		},
	}
}

func newDAGIntegrationModel(
	t *testing.T,
	plan DAGPlan,
) *dagTestModel {
	t.Helper()

	data, err := json.Marshal(plan)
	if err != nil {
		t.Fatal(err)
	}

	return &dagTestModel{
		planJSON: string(data),
	}
}

func newDAGIntegrationAgent(
	t *testing.T,
	mock *dagTestModel,
	registry *tool.Registry,
	budget RunBudget,
) *Agent {
	t.Helper()

	if registry == nil {
		registry = tool.NewRegistry()
	}

	return newTestAgent(
		t,
		mock,
		registry,
		budget,
		8192,
	)
}

func TestRunDAG(t *testing.T) {
	mock := newDAGIntegrationModel(
		t,
		newDAGIntegrationPlan(),
	)

	mock.taskHandler = func(
		ctx context.Context,
		prompt dagTestPrompt,
		request schema.GenerateRequest,
	) (*schema.GenerateResponse, error) {
		switch prompt.TaskID {
		case "A":
			if len(prompt.Dependencies) != 0 {
				return nil, errors.New("A should be root")
			}

			return dagStopResponse("port=8080"), nil

		case "B":
			if len(prompt.Dependencies) != 0 {
				return nil, errors.New("B should be root")
			}

			return dagStopResponse(
				"address already in use",
			), nil

		case "C":
			if len(prompt.Dependencies) != 2 {
				return nil, errors.New(
					"missing dependencies",
				)
			}

			if prompt.Dependencies["A"].Answer != "port=8080" {
				return nil, errors.New("missing config evidence")
			}

			if prompt.Dependencies["B"].Answer !=
				"address already in use" {
				return nil, errors.New("missing log evidence")
			}

			return dagStopResponse("port conflict"), nil

		default:
			return nil, errors.New("unexpected task")
		}
	}

	agent := newDAGIntegrationAgent(
		t,
		mock,
		nil,
		RunBudget{
			MaxModelCalls: 10,
			MaxToolCalls:  10,
		},
	)

	result, err := agent.RunDAG(
		context.Background(),
		"run-001",
		"分析服务启动失败原因",
	)
	if err != nil {
		t.Fatal(err)
	}

	if result.Status != RunSucceeded {
		t.Fatalf("unexpected status: %s", result.Status)
	}

	if result.Answer != "port conflict" {
		t.Fatal("unexpected answer")
	}

	if len(result.Tasks) != 3 {
		t.Fatal("missing task results")
	}

	if len(result.Verifications) != 1 ||
		!result.Verifications[0].Passed {
		t.Fatal("verification failed")
	}

	for _, state := range result.GraphResult.NodeStates {
		if state.Status != graph.NodeSucceeded {
			t.Fatalf(
				"node %s did not succeed",
				state.ID,
			)
		}
	}

	// Planning 1 + Tasks 3 + Synthesis 1 + Verification 1
	if result.ModelCalls != 6 ||
		mock.calls.Load() != 6 {
		t.Fatal("incorrect model call count")
	}

	if result.ToolCalls != 0 {
		t.Fatal("unexpected tool calls")
	}

	if result.Usage.InputTokens != 60 ||
		result.Usage.OutputTokens != 12 {
		t.Fatalf("incorrect usage: %+v", result.Usage)
	}

	taskSteps := make(map[string]int)

	for i, step := range result.Steps {
		if step.Index != i+1 {
			t.Fatal("incorrect global step index")
		}

		if step.TaskID != "" {
			taskSteps[step.TaskID]++
		}
	}

	for _, id := range []string{"A", "B", "C"} {
		if taskSteps[id] != 1 {
			t.Fatalf("missing step for task %s", id)
		}
	}
}

func TestRunDAGParallelTasks(t *testing.T) {
	mock := newDAGIntegrationModel(
		t,
		newDAGIntegrationPlan(),
	)

	aStarted := make(chan struct{})
	bStarted := make(chan struct{})

	mock.taskHandler = func(
		ctx context.Context,
		prompt dagTestPrompt,
		request schema.GenerateRequest,
	) (*schema.GenerateResponse, error) {
		switch prompt.TaskID {
		case "A":
			close(aStarted)

			select {
			case <-bStarted:
				return dagStopResponse("A done"), nil
			case <-ctx.Done():
				return nil, ctx.Err()
			}

		case "B":
			close(bStarted)

			select {
			case <-aStarted:
				return dagStopResponse("B done"), nil
			case <-ctx.Done():
				return nil, ctx.Err()
			}

		case "C":
			if len(prompt.Dependencies) != 2 {
				return nil, errors.New(
					"dependencies not ready",
				)
			}

			return dagStopResponse("C done"), nil

		default:
			return nil, errors.New("unknown task")
		}
	}

	agent := newDAGIntegrationAgent(
		t,
		mock,
		nil,
		RunBudget{
			MaxModelCalls: 10,
			MaxToolCalls:  10,
		},
	)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		3*time.Second,
	)
	defer cancel()

	result, err := agent.RunDAG(
		ctx,
		"parallel-run",
		"test parallel tasks",
	)
	if err != nil {
		t.Fatal(err)
	}

	if result.Status != RunSucceeded {
		t.Fatal("parallel execution failed")
	}
	seenCalls := make(map[int]bool)
	seenTasks := make(map[string]bool)
	for _, attempt := range result.ModelAttempts {
		if seenCalls[attempt.ModelCall] {
			t.Fatalf("duplicate model call: %d", attempt.ModelCall)
		}
		seenCalls[attempt.ModelCall] = true
		if attempt.Phase == PhaseTask {
			seenTasks[attempt.TaskID] = true
		}
	}
	if len(seenCalls) != result.ModelCalls || !seenTasks["A"] || !seenTasks["B"] || !seenTasks["C"] {
		t.Fatalf("missing DAG observations: %+v", result.ModelAttempts)
	}

}

func TestRunDAGSharedBudget(t *testing.T) {
	mock := newDAGIntegrationModel(
		t,
		newDAGIntegrationPlan(),
	)

	agent := newDAGIntegrationAgent(
		t,
		mock,
		nil,
		RunBudget{
			MaxModelCalls: 3,
			MaxToolCalls:  10,
		},
	)

	result, err := agent.RunDAG(
		context.Background(),
		"budget-run",
		"test shared budget",
	)

	if !errors.Is(err, ErrBudgetExceeded) {
		t.Fatalf("unexpected error: %v", err)
	}

	if result.Status != RunBudgetExceeded {
		t.Fatalf("unexpected status: %s", result.Status)
	}

	if result.ModelCalls != 3 ||
		mock.calls.Load() != 3 {
		t.Fatal("global model budget was exceeded")
	}

	if result.GraphResult.NodeStates["C"].Status != graph.NodeFailed {
		t.Fatal("C should fail because budget is exhausted")
	}

	if result.Usage.InputTokens != 30 ||
		result.Usage.OutputTokens != 6 {
		t.Fatal("usage before budget exhaustion was lost")
	}
}

func TestRunDAGInvalidPlan(t *testing.T) {
	plan := DAGPlan{
		Tasks: []DAGTask{
			{
				ID:        "A",
				Goal:      "execute A",
				DependsOn: []string{"B"},
			},
			{
				ID:        "B",
				Goal:      "execute B",
				DependsOn: []string{"A"},
			},
		},
	}

	mock := newDAGIntegrationModel(t, plan)

	agent := newDAGIntegrationAgent(
		t,
		mock,
		nil,
		RunBudget{
			MaxModelCalls: 10,
			MaxToolCalls:  10,
		},
	)

	result, err := agent.RunDAG(
		context.Background(),
		"invalid-plan",
		"test cycle",
	)

	if !errors.Is(err, graph.ErrCycleDetected) {
		t.Fatalf("unexpected error: %v", err)
	}

	if result.Status != RunFailed {
		t.Fatal("invalid DAG should fail")
	}

	if result.ModelCalls != 1 {
		t.Fatal("invalid DAG should not execute tasks")
	}

	if result.ToolCalls != 0 {
		t.Fatal("invalid DAG should not execute tools")
	}

	if len(result.Tasks) != 0 {
		t.Fatal("unexpected task results")
	}
}

func TestRunDAGVerificationFailed(t *testing.T) {
	mock := newDAGIntegrationModel(
		t,
		newDAGIntegrationPlan(),
	)

	mock.verificationFailed = true

	agent := newDAGIntegrationAgent(
		t,
		mock,
		nil,
		RunBudget{
			MaxModelCalls: 10,
			MaxToolCalls:  10,
		},
	)

	result, err := agent.RunDAG(
		context.Background(),
		"verification-run",
		"test verification",
	)

	if !errors.Is(err, ErrDAGVerificationFailed) {
		t.Fatalf("unexpected error: %v", err)
	}

	if result.Status != RunFailed {
		t.Fatal("verification failure should fail the run")
	}

	if result.Answer != "" {
		t.Fatal("unverified answer should not be returned")
	}

	if len(result.Tasks) != 3 {
		t.Fatal("task results were lost")
	}

	if len(result.Verifications) != 1 ||
		result.Verifications[0].Passed {
		t.Fatal("missing verification failure")
	}

	if result.ModelCalls != 6 {
		t.Fatal("unexpected model call count")
	}
}

// 用于验证真实工具调用及 History 隔离。
type dagConfigTool struct {
	calls atomic.Int32
}

func (t *dagConfigTool) Info() schema.ToolInfo {
	return schema.ToolInfo{
		Name:        "read_config",
		Description: "读取配置文件",
		Parameters: json.RawMessage(
			`{"type":"object","properties":{},"additionalProperties":false}`,
		),
		ParallelSafe: false,
	}
}

func (t *dagConfigTool) Execute(
	ctx context.Context,
	arguments string,
) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}

	t.calls.Add(1)

	return "port=8080", nil
}

func dagToolResponse() *schema.GenerateResponse {
	return &schema.GenerateResponse{
		Message: schema.Message{
			Role: schema.RoleAssistant,
			ToolCalls: []schema.ToolCall{
				{
					ID:        "config-call-1",
					Name:      "read_config",
					Arguments: `{}`,
				},
			},
		},
		FinishReason: schema.FinishToolCalls,
		Usage: schema.TokenUsage{
			InputTokens:  10,
			OutputTokens: 2,
		},
	}
}

func TestRunDAGToolHistoryIsolation(t *testing.T) {
	registry := tool.NewRegistry()

	configTool := &dagConfigTool{}

	if err := registry.Register(configTool); err != nil {
		t.Fatal(err)
	}

	mock := newDAGIntegrationModel(
		t,
		newDAGIntegrationPlan(),
	)

	mock.taskHandler = func(
		ctx context.Context,
		prompt dagTestPrompt,
		request schema.GenerateRequest,
	) (*schema.GenerateResponse, error) {
		hasToolResult := false

		for _, message := range request.History {
			if message.Role == schema.RoleTool {
				hasToolResult = true

				if prompt.TaskID != "A" {
					return nil, errors.New(
						"task history leaked",
					)
				}

				if !strings.Contains(
					message.Content,
					"port=8080",
				) {
					return nil, errors.New(
						"incorrect tool result",
					)
				}
			}
		}

		switch prompt.TaskID {
		case "A":
			if !hasToolResult {
				return dagToolResponse(), nil
			}

			return dagStopResponse("port=8080"), nil

		case "B":
			return dagStopResponse("log result"), nil

		case "C":
			if prompt.Dependencies["A"].Answer != "port=8080" {
				return nil, errors.New(
					"missing dependency output",
				)
			}

			return dagStopResponse("port conflict"), nil

		default:
			return nil, errors.New("unexpected task")
		}
	}

	agent := newDAGIntegrationAgent(
		t,
		mock,
		registry,
		RunBudget{
			MaxModelCalls: 20,
			MaxToolCalls:  10,
		},
	)

	result, err := agent.RunDAG(
		context.Background(),
		"tool-run",
		"test tool history isolation",
	)
	if err != nil {
		t.Fatal(err)
	}

	if result.Status != RunSucceeded {
		t.Fatal("run did not succeed")
	}

	if configTool.calls.Load() != 1 ||
		result.ToolCalls != 1 {
		t.Fatal("incorrect tool execution count")
	}

	// Planning 1 + A 2 + B 1 + C 1
	// + Synthesis 1 + Verification 1
	if result.ModelCalls != 7 {
		t.Fatalf(
			"unexpected model calls: %d",
			result.ModelCalls,
		)
	}

	if result.Usage.InputTokens != 70 ||
		result.Usage.OutputTokens != 14 {
		t.Fatal("incorrect token usage")
	}

	for _, message := range result.History {
		if message.Role == schema.RoleTool {
			t.Fatal("child tool history leaked into parent")
		}
	}

	foundEvidence := false

	for _, step := range result.Steps {
		if step.TaskID == "A" &&
			len(step.ToolResults) > 0 {
			foundEvidence = true
		}
	}

	if !foundEvidence {
		t.Fatal("tool evidence was lost during aggregation")
	}
}

func TestRunDAGTaskFailure(t *testing.T) {
	plan := DAGPlan{
		Tasks: []DAGTask{
			{
				ID:        "A",
				Goal:      "读取配置",
				DependsOn: []string{},
			},
			{
				ID:        "B",
				Goal:      "检查端口",
				DependsOn: []string{"A"},
			},
		},
	}

	registry := tool.NewRegistry()

	if err := registry.Register(
		&dagConfigTool{},
	); err != nil {
		t.Fatal(err)
	}

	mock := newDAGIntegrationModel(t, plan)

	expectedErr := errors.New(
		"model service unavailable",
	)

	mock.taskHandler = func(
		ctx context.Context,
		prompt dagTestPrompt,
		request schema.GenerateRequest,
	) (*schema.GenerateResponse, error) {
		if prompt.TaskID != "A" {
			return nil, errors.New(
				"blocked task was executed",
			)
		}

		for _, message := range request.History {
			if message.Role == schema.RoleTool {
				return nil, expectedErr
			}
		}

		// A 第一次模型调用成功并执行工具，
		// 第二次模型调用失败。
		return dagToolResponse(), nil
	}

	agent := newDAGIntegrationAgent(
		t,
		mock,
		registry,
		RunBudget{
			MaxModelCalls: 10,
			MaxToolCalls:  10,
		},
	)

	result, err := agent.RunDAG(
		context.Background(),
		"failure-run",
		"test task failure",
	)

	if !errors.Is(err, expectedErr) {
		t.Fatalf("unexpected error: %v", err)
	}

	if result.Status != RunFailed {
		t.Fatal("expected failed run")
	}

	states := result.GraphResult.NodeStates

	if states["A"].Status != graph.NodeFailed {
		t.Fatal("A should fail")
	}

	if states["B"].Status != graph.NodeSkipped {
		t.Fatal("B should be skipped")
	}

	if result.ModelCalls != 3 {
		t.Fatal("incorrect model call count")
	}

	if result.ToolCalls != 1 {
		t.Fatal("tool call count was lost")
	}

	// Planning 和 A 的第一次模型调用均有 Usage。
	if result.Usage.InputTokens != 20 ||
		result.Usage.OutputTokens != 4 {
		t.Fatalf(
			"usage before failure was lost: %+v",
			result.Usage,
		)
	}

	foundEvidence := false

	for _, step := range result.Steps {
		if step.TaskID == "A" &&
			len(step.ToolResults) > 0 {
			foundEvidence = true
		}
	}

	if !foundEvidence {
		t.Fatal("failed task execution records were lost")
	}
}

func TestRunDAGStream(t *testing.T) {
	mock := newDAGIntegrationModel(
		t,
		newDAGIntegrationPlan(),
	)

	agent := newDAGIntegrationAgent(
		t,
		mock,
		nil,
		RunBudget{
			MaxModelCalls: 10,
			MaxToolCalls:  10,
		},
	)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		3*time.Second,
	)
	defer cancel()

	events, results := agent.RunDAGStream(
		ctx,
		"stream-run",
		"test stream",
	)

	var sequence int64

	runStarted := 0
	runFinished := 0

	taskEvents := make(map[string]int)
	modelCalls := make(map[int]bool)

	for event := range events {
		sequence++

		if event.Sequence != sequence {
			t.Fatalf(
				"want sequence=%d got=%d",
				sequence,
				event.Sequence,
			)
		}

		if event.RunID != "stream-run" {
			t.Fatal("incorrect RunID")
		}

		switch event.Type {
		case EventRunStarted:
			runStarted++

		case EventRunFinished:
			runFinished++

		case EventModelStarted:
			if modelCalls[event.ModelCall] {
				t.Fatalf(
					"duplicate model call ID: %d",
					event.ModelCall,
				)
			}

			modelCalls[event.ModelCall] = true
		}

		if event.TaskID != "" {
			taskEvents[event.TaskID]++
		}
	}

	outcome, ok := <-results

	if !ok {
		t.Fatal("missing stream result")
	}

	if outcome.Err != nil {
		t.Fatal(outcome.Err)
	}

	if outcome.Result.Status != RunSucceeded {
		t.Fatal("stream run failed")
	}

	if runStarted != 1 || runFinished != 1 {
		t.Fatal("incorrect run lifecycle events")
	}

	for _, id := range []string{"A", "B", "C"} {
		if taskEvents[id] == 0 {
			t.Fatalf("missing events for task %s", id)
		}
	}

	if len(modelCalls) != 6 {
		t.Fatal("missing model invocation events")
	}
}

func TestRunDAGContextCanceled(t *testing.T) {
	mock := newDAGIntegrationModel(
		t,
		newDAGIntegrationPlan(),
	)

	started := make(chan string, 2)
	exited := make(chan string, 2)

	mock.taskHandler = func(
		ctx context.Context,
		prompt dagTestPrompt,
		request schema.GenerateRequest,
	) (*schema.GenerateResponse, error) {
		started <- prompt.TaskID

		defer func() {
			exited <- prompt.TaskID
		}()

		<-ctx.Done()

		return nil, ctx.Err()
	}

	agent := newDAGIntegrationAgent(
		t,
		mock,
		nil,
		RunBudget{
			MaxModelCalls: 10,
			MaxToolCalls:  10,
		},
	)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		3*time.Second,
	)
	defer cancel()

	done := make(chan StreamResult[DAGRunResult], 1)

	go func() {
		result, err := agent.RunDAG(
			ctx,
			"cancel-run",
			"test cancellation",
		)

		done <- StreamResult[DAGRunResult]{
			Result: result,
			Err:    err,
		}
	}()

	// 等待 A 和 B 均进入模型调用。
	for i := 0; i < 2; i++ {
		select {
		case <-started:

		case <-ctx.Done():
			t.Fatal("parallel tasks did not start")
		}
	}

	cancel()

	select {
	case outcome := <-done:
		if !errors.Is(outcome.Err, context.Canceled) {
			t.Fatalf(
				"unexpected error: %v",
				outcome.Err,
			)
		}

		if outcome.Result.Status != RunCanceled {
			t.Fatal("expected canceled run")
		}

		states := outcome.Result.GraphResult.NodeStates

		for _, id := range []string{"A", "B"} {
			if states[id].Status != graph.NodeCanceled {
				t.Fatal(
					fmt.Sprintf(
						"task %s should be canceled",
						id,
					),
				)
			}
		}

		if states["C"].Status != graph.NodeSkipped {
			t.Fatal("C should be skipped")
		}

	case <-time.After(3 * time.Second):
		t.Fatal("DAG did not stop after cancellation")
	}

	// Graph 返回时所有已经启动的 Worker 都必须退出。
	if len(exited) != 2 {
		t.Fatal("run returned before workers exited")
	}
}
