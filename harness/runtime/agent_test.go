package runtime

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"hino/components/model"
	"hino/components/structured"
	"hino/components/tool"
	"hino/harness/contextmgr"
	"hino/harness/token"
	"hino/schema"
)

type modelStep struct {
	response *schema.GenerateResponse
	err      error
}

type scriptedModel struct {
	steps    []modelStep
	requests []schema.GenerateRequest
}

var _ model.ChatModel = (*scriptedModel)(nil)

func (m *scriptedModel) Generate(
	ctx context.Context,
	request schema.GenerateRequest,
) (*schema.GenerateResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	index := len(m.requests)

	m.requests = append(
		m.requests,
		request.Clone(),
	)

	if index >= len(m.steps) {
		return nil, errors.New("mock model exhausted")
	}

	step := m.steps[index]

	if step.err != nil {
		return nil, step.err
	}

	if step.response == nil {
		return nil, nil
	}

	response := step.response.Clone()

	return &response, nil
}

func makeStopResponse(
	answer string,
) *schema.GenerateResponse {
	return &schema.GenerateResponse{
		Message:      schema.AssistantMessage(answer),
		FinishReason: schema.FinishStop,
		Usage: schema.TokenUsage{
			InputTokens:  100,
			OutputTokens: 20,
		},
	}
}

func makeToolResponse(
	calls ...schema.ToolCall,
) *schema.GenerateResponse {
	message := schema.AssistantMessage("")
	message.ToolCalls = calls

	return &schema.GenerateResponse{
		Message:      message,
		FinishReason: schema.FinishToolCalls,
		Usage: schema.TokenUsage{
			InputTokens:  100,
			OutputTokens: 20,
		},
	}
}

func makePortCall(
	id string,
	port int,
) schema.ToolCall {
	return schema.ToolCall{
		ID:        id,
		Name:      "query_port",
		Arguments: fmt.Sprintf(`{"port":%d}`, port),
	}
}

type testPortInput struct {
	Port int `json:"port" jsonschema:"required,minimum=1,maximum=65535"`
}

type testPortOutput struct {
	Occupied bool `json:"occupied"`
}

func newPortRegistry(
	t *testing.T,
	handler tool.Handler[testPortInput, testPortOutput],
) *tool.Registry {
	t.Helper()

	registry := tool.NewRegistry()

	portTool, err := tool.NewGenericTool(
		structured.NewSchemaRegistry(),
		tool.Config{
			Name:         "query_port",
			Capability:   schema.CapabilityRead,
			Description:  "Check port status",
			ParallelSafe: true,
		},
		handler,
	)
	if err != nil {
		t.Fatal(err)
	}

	if err := registry.Register(portTool); err != nil {
		t.Fatal(err)
	}

	return registry
}

func successfulPortHandler(
	ctx context.Context,
	input testPortInput,
) (testPortOutput, error) {
	return testPortOutput{
		Occupied: true,
	}, nil
}

func newTestAgent(
	t *testing.T,
	chatModel model.ChatModel,
	registry *tool.Registry,
	budget RunBudget,
	contextWindow int,
) *Agent {
	t.Helper()

	manager, err := contextmgr.NewManager(
		token.NewEstimator(),
		contextmgr.Budget{
			ContextWindow:  contextWindow,
			ReservedOutput: 64,
			SafetyMargin:   16,
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	agent, err := NewAgent(
		chatModel,
		registry,
		tool.ExecutorConfig{
			MaxConcurrent: 2,
		},
		manager,
		structured.NewSchemaRegistry(),
		AgentConfig{
			SystemPrompt:    "You are a diagnostic agent.",
			MaxOutputTokens: 64,
			Temperature:     0,
			Budget:          budget,
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	return agent
}

func assertRunResult(
	t *testing.T,
	result RunResult,
	status RunStatus,
	modelCalls int,
	toolCalls int,
	steps int,
) {
	t.Helper()

	if result.Status != status {
		t.Fatalf(
			"status=%s, want=%s, error=%s",
			result.Status, status, result.Error,
		)
	}

	if result.ModelCalls != modelCalls {
		t.Fatalf(
			"model calls=%d, want=%d",
			result.ModelCalls, modelCalls,
		)
	}

	if result.ToolCalls != toolCalls {
		t.Fatalf(
			"tool calls=%d, want=%d",
			result.ToolCalls, toolCalls,
		)
	}

	if len(result.Steps) != steps {
		t.Fatalf(
			"steps=%d, want=%d",
			len(result.Steps), steps,
		)
	}

	if result.StartedAt.IsZero() ||
		result.FinishedAt.IsZero() {
		t.Fatal("missing run timestamps")
	}
}
