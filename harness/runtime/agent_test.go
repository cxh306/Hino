package runtime

import (
	"context"
	"errors"
	"fmt"
	"hino/components/tool/utils"
	"testing"

	"hino/components/model"
	"hino/components/structured"
	"hino/components/tool"
	"hino/harness/contextmgr"
	"hino/harness/token"
	"hino/schema"
)

type modelStep struct {
	response *schema.Message
	err      error
}

type scriptedModel struct {
	steps    []modelStep
	requests []model.MockRequest
}

var _ model.BaseChatModel = (*scriptedModel)(nil)

func (m *scriptedModel) Generate(ctx context.Context, input []*schema.Message, opts ...model.Option) (*schema.Message, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	index := len(m.requests)
	messages := make([]*schema.Message, len(input))
	for i, msg := range input {
		if msg != nil {
			messages[i] = msg.Clone()
		}
	}
	m.requests = append(m.requests, model.MockRequest{Input: messages, Options: model.GetCommonOptions(nil, opts...), ResponseFormat: model.ResolveResponseFormat(opts...)})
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
	return step.response.Clone(), nil
}
func (m *scriptedModel) Stream(ctx context.Context, input []*schema.Message, opts ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	msg, err := m.Generate(ctx, input, opts...)
	if err != nil {
		return nil, err
	}
	return schema.StreamReaderFromArray([]*schema.Message{msg}), nil
}

func makeStopResponse(
	answer string,
) *schema.Message {
	return testResponse(schema.AssistantMessage(answer, nil), schema.FinishStop, &schema.TokenUsage{
		PromptTokens:     100,
		CompletionTokens: 20,
		TotalTokens:      120,
	})
}

func makeToolResponse(
	calls ...schema.ToolCall,
) *schema.Message {
	message := schema.AssistantMessage("", nil)
	message.ToolCalls = calls

	return testResponse(message, schema.FinishToolCalls, &schema.TokenUsage{
		PromptTokens:     100,
		CompletionTokens: 20,
		TotalTokens:      120,
	})
}

func makePortCall(
	id string,
	port int,
) schema.ToolCall {
	return schema.ToolCall{ID: id, Function: schema.FunctionCall{Name: "query_port", Arguments: fmt.Sprintf(`{"port":%d}`, port)}}
}

type testPortInput struct {
	Port int `json:"port" jsonschema:"required,minimum=1,maximum=65535"`
}

type testPortOutput struct {
	Occupied bool `json:"occupied"`
}

func newPortRegistry(
	t *testing.T,
	handler utils.InvokeFunc[testPortInput, testPortOutput],
) *tool.Registry {
	t.Helper()

	registry := tool.NewRegistry()

	portTool, err := utils.InferTool(
		"query_port",
		"Check port status",
		handler,
		utils.WithParallelSafe(true),
		utils.WithSchemaValidation(),
	)

	if err != nil {
		t.Fatal(err)
	}

	if err := registry.Register(
		context.Background(),
		portTool,
	); err != nil {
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
	chatModel model.BaseChatModel,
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
		AgentConfig{
			SystemPrompt:    "You are a diagnostic agent.",
			MaxOutputTokens: 64,
			Temperature:     0,
			Budget:          budget,
		},
		structured.NewSchemaRegistry(),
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

func testResponse(msg *schema.Message, reason schema.FinishReason, usage *schema.TokenUsage) *schema.Message {
	msg.ResponseMeta = &schema.ResponseMeta{FinishReason: string(reason), Usage: usage}
	return msg
}
