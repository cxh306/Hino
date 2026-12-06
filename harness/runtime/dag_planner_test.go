package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"hino/components/tool"
	"hino/schema"
)

func newDAGPlannerTestState(
	t *testing.T,
	budget RunBudget,
) *RunState {
	t.Helper()

	state, err := NewRunState(
		"dag-test-run",
		[]schema.Message{
			schema.SystemMessage("test agent"),
			schema.UserMessage("test goal"),
		},
		budget,
	)
	if err != nil {
		t.Fatal(err)
	}

	if err := state.Start(); err != nil {
		t.Fatal(err)
	}

	return state
}

func newDAGPlannerTestAgent(
	t *testing.T,
	mock *scriptedModel,
	budget RunBudget,
) *Agent {
	t.Helper()

	return newTestAgent(
		t,
		mock,
		tool.NewRegistry(),
		budget,
		8192,
	)
}

func marshalTestDAGPlan(
	t *testing.T,
	plan DAGPlan,
) string {
	t.Helper()

	data, err := json.Marshal(plan)
	if err != nil {
		t.Fatal(err)
	}

	return string(data)
}

func TestCreateDAGPlan(t *testing.T) {
	expected := newTestDAGPlan()

	mock := &scriptedModel{
		steps: []modelStep{
			{
				response: makeStopResponse(
					marshalTestDAGPlan(t, expected),
				),
			},
		},
	}

	budget := RunBudget{
		MaxModelCalls: 10,
		MaxToolCalls:  10,
	}

	agent := newDAGPlannerTestAgent(
		t,
		mock,
		budget,
	)

	state := newDAGPlannerTestState(t, budget)

	plan, err := agent.createDAGPlan(
		context.Background(),
		state,
		"分析服务启动失败的原因",
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(plan, expected) {
		t.Fatalf(
			"want %+v, got %+v",
			expected,
			plan,
		)
	}

	if len(mock.requests) != 1 {
		t.Fatal("expected one model request")
	}

	if state.Budget().ModelCalls() != 1 {
		t.Fatal("model call budget was not consumed")
	}

	if state.Budget().ToolCalls() != 0 {
		t.Fatal("planner should not execute tools")
	}
}

func TestCreateDAGPlanInvalidJSON(t *testing.T) {
	tests := []struct {
		name   string
		output string
	}{
		{
			name:   "invalid JSON",
			output: "this is not JSON",
		},
		{
			name:   "missing tasks",
			output: `{}`,
		},
		{
			name: "missing task goal",
			output: `{
				"tasks": [
					{
						"id": "A",
						"depends_on": []
					}
				]
			}`,
		},
		{
			name: "invalid dependency type",
			output: `{
				"tasks": [
					{
						"id": "A",
						"goal": "execute A",
						"depends_on": "B"
					}
				]
			}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock := &scriptedModel{
				steps: []modelStep{
					{
						response: makeStopResponse(
							tt.output,
						),
					},
				},
			}

			budget := RunBudget{
				MaxModelCalls: 10,
				MaxToolCalls:  10,
			}

			agent := newDAGPlannerTestAgent(
				t,
				mock,
				budget,
			)

			state := newDAGPlannerTestState(
				t,
				budget,
			)

			_, err := agent.createDAGPlan(
				context.Background(),
				state,
				"test goal",
				nil,
			)

			if err == nil {
				t.Fatal("expected structured output error")
			}
		})
	}
}

func TestCreateDAGPlanInvalidDependency(t *testing.T) {
	invalidPlan := DAGPlan{
		Tasks: []DAGTask{
			{
				ID:        "A",
				Goal:      "execute A",
				DependsOn: []string{"unknown"},
			},
		},
	}

	mock := &scriptedModel{
		steps: []modelStep{
			{
				response: makeStopResponse(
					marshalTestDAGPlan(
						t,
						invalidPlan,
					),
				),
			},
		},
	}

	budget := RunBudget{
		MaxModelCalls: 10,
		MaxToolCalls:  10,
	}

	agent := newDAGPlannerTestAgent(
		t,
		mock,
		budget,
	)

	state := newDAGPlannerTestState(t, budget)

	_, err := agent.createDAGPlan(
		context.Background(),
		state,
		"test goal",
		nil,
	)

	if !errors.Is(err, ErrInvalidDAGPlan) {
		t.Fatalf(
			"want ErrInvalidDAGPlan, got %v",
			err,
		)
	}
}

func TestCreateDAGPlanRequest(t *testing.T) {
	mock := &scriptedModel{
		steps: []modelStep{
			{
				response: makeStopResponse(
					marshalTestDAGPlan(
						t,
						newTestDAGPlan(),
					),
				),
			},
		},
	}

	budget := RunBudget{
		MaxModelCalls: 10,
		MaxToolCalls:  10,
	}

	agent := newDAGPlannerTestAgent(
		t,
		mock,
		budget,
	)

	state := newDAGPlannerTestState(t, budget)

	toolInfos := []schema.ToolInfo{
		{
			Name:        "read_config",
			Description: "读取配置文件",
			Parameters: json.RawMessage(`{
				"type": "object",
				"properties": {
					"path": {
						"type": "string"
					}
				},
				"required": ["path"]
			}`),
			ParallelSafe: true,
		},
		{
			Name:        "read_log",
			Description: "读取日志文件",
			Parameters: json.RawMessage(`{
				"type": "object",
				"properties": {
					"path": {
						"type": "string"
					}
				},
				"required": ["path"]
			}`),
			ParallelSafe: true,
		},
	}

	goal := "分析服务启动失败原因"

	_, err := agent.createDAGPlan(
		context.Background(),
		state,
		goal,
		toolInfos,
	)
	if err != nil {
		t.Fatal(err)
	}

	if len(mock.requests) != 1 {
		t.Fatal("expected one model request")
	}

	request := mock.requests[0]

	// 验证 Structured Output。
	if request.ResponseFormat == nil {
		t.Fatal("missing response format")
	}

	if request.ResponseFormat.Name != "dag_plan" {
		t.Fatal("unexpected schema name")
	}

	if !request.ResponseFormat.Strict {
		t.Fatal("expected strict structured output")
	}

	if len(request.ResponseFormat.Schema) == 0 {
		t.Fatal("missing JSON schema")
	}

	for _, field := range []string{
		`"tasks"`,
		`"id"`,
		`"goal"`,
		`"depends_on"`,
	} {
		if !strings.Contains(
			string(request.ResponseFormat.Schema),
			field,
		) {
			t.Fatalf(
				"missing schema field: %s",
				field,
			)
		}
	}

	// Planner 不允许直接调用工具。
	if len(request.ToolInfo) != 0 {
		t.Fatal("planner should not register callable tools")
	}

	// Planner 使用独立 History。
	if len(request.History) != 2 {
		t.Fatalf(
			"unexpected history length: %d",
			len(request.History),
		)
	}

	if request.History[0].Role != schema.RoleSystem {
		t.Fatal("missing system message")
	}

	if request.History[1].Role != schema.RoleUser {
		t.Fatal("missing user message")
	}

	prompt := request.History[1].Content

	for _, value := range []string{
		goal,
		"read_config",
		"read_log",
		"available_tools",
	} {
		if !strings.Contains(prompt, value) {
			t.Fatalf(
				"missing planning input: %s",
				value,
			)
		}
	}
}

func TestCreateDAGPlanModelError(t *testing.T) {
	expectedErr := errors.New(
		"model service unavailable",
	)

	mock := &scriptedModel{
		steps: []modelStep{
			{
				err: expectedErr,
			},
		},
	}

	budget := RunBudget{
		MaxModelCalls: 10,
		MaxToolCalls:  10,
	}

	agent := newDAGPlannerTestAgent(
		t,
		mock,
		budget,
	)

	state := newDAGPlannerTestState(t, budget)

	_, err := agent.createDAGPlan(
		context.Background(),
		state,
		"test goal",
		nil,
	)

	if !errors.Is(err, expectedErr) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestCreateDAGPlanBudget(t *testing.T) {
	output := marshalTestDAGPlan(
		t,
		newTestDAGPlan(),
	)

	mock := &scriptedModel{
		steps: []modelStep{
			{
				response: makeStopResponse(output),
			},
			{
				response: makeStopResponse(output),
			},
		},
	}

	budget := RunBudget{
		MaxModelCalls: 1,
		MaxToolCalls:  10,
	}

	agent := newDAGPlannerTestAgent(
		t,
		mock,
		budget,
	)

	state := newDAGPlannerTestState(t, budget)

	ctx := context.Background()

	_, err := agent.createDAGPlan(
		ctx,
		state,
		"first planning",
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}

	_, err = agent.createDAGPlan(
		ctx,
		state,
		"second planning",
		nil,
	)

	if err == nil {
		t.Fatal("expected budget exceeded error")
	}

	if len(mock.requests) != 1 {
		t.Fatal("model called after budget exhausted")
	}

	if state.Budget().ModelCalls() != 1 {
		t.Fatal("unexpected model call count")
	}
}

func TestCreateDAGPlanContextCanceled(t *testing.T) {
	mock := &scriptedModel{
		steps: []modelStep{
			{
				response: makeStopResponse(
					marshalTestDAGPlan(
						t,
						newTestDAGPlan(),
					),
				),
			},
		},
	}

	budget := RunBudget{
		MaxModelCalls: 10,
		MaxToolCalls:  10,
	}

	agent := newDAGPlannerTestAgent(
		t,
		mock,
		budget,
	)

	state := newDAGPlannerTestState(t, budget)

	ctx, cancel := context.WithCancel(
		context.Background(),
	)

	cancel()

	_, err := agent.createDAGPlan(
		ctx,
		state,
		"test goal",
		nil,
	)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(mock.requests) != 0 {
		t.Fatal("canceled planner should not call model")
	}
}

func TestCreateDAGPlanUnexpectedToolCalls(t *testing.T) {
	mock := &scriptedModel{
		steps: []modelStep{
			{
				response: makeToolResponse(
					makePortCall("call-1", 8080),
				),
			},
		},
	}

	budget := RunBudget{
		MaxModelCalls: 10,
		MaxToolCalls:  10,
	}

	agent := newDAGPlannerTestAgent(
		t,
		mock,
		budget,
	)

	state := newDAGPlannerTestState(t, budget)

	_, err := agent.createDAGPlan(
		context.Background(),
		state,
		"test goal",
		nil,
	)

	if !errors.Is(err, ErrUnexpectedToolCalls) {
		t.Fatalf("unexpected error: %v", err)
	}

	if state.Budget().ToolCalls() != 0 {
		t.Fatal("planner should not execute tools")
	}
}

func TestBuildDAGPlanningPrompt(t *testing.T) {
	goal := "分析服务启动失败原因"

	toolInfos := []schema.ToolInfo{
		{
			Name:        "read_config",
			Description: "读取配置文件",
			Parameters: json.RawMessage(`{
				"type": "object"
			}`),
		},
	}

	prompt, err := buildDAGPlanningPrompt(
		goal,
		toolInfos,
	)
	if err != nil {
		t.Fatal(err)
	}

	var input struct {
		Goal  string            `json:"goal"`
		Tools []schema.ToolInfo `json:"available_tools"`
	}

	if err := json.Unmarshal(
		[]byte(prompt),
		&input,
	); err != nil {
		t.Fatal(err)
	}

	if input.Goal != goal {
		t.Fatal("unexpected goal")
	}

	if len(input.Tools) != 1 ||
		input.Tools[0].Name != "read_config" {
		t.Fatal("unexpected available tools")
	}
}

func TestBuildDAGPlanningPromptWithoutTools(t *testing.T) {
	prompt, err := buildDAGPlanningPrompt(
		"test goal",
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}

	var input struct {
		Tools []schema.ToolInfo `json:"available_tools"`
	}

	if err := json.Unmarshal(
		[]byte(prompt),
		&input,
	); err != nil {
		t.Fatal(err)
	}

	if input.Tools == nil {
		t.Fatal("expected empty array instead of null")
	}

	if len(input.Tools) != 0 {
		t.Fatal("unexpected available tools")
	}
}

func TestBuildDAGPlanningPromptInvalidSchema(t *testing.T) {
	_, err := buildDAGPlanningPrompt(
		"test goal",
		[]schema.ToolInfo{
			{
				Name:       "invalid_tool",
				Parameters: json.RawMessage(`invalid JSON`),
			},
		},
	)

	if err == nil {
		t.Fatal("expected JSON marshal error")
	}
}
