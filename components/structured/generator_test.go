package structured

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"hino/components/model"
	"hino/schema"
)

func newTestGenerator(
	t *testing.T,
	maxRepairs int,
	steps ...model.MockStep,
) (*Generator, *model.MockModel) {

	t.Helper()

	mock := model.NewMockModel(steps...)

	generator, err := NewGenerator(
		mock,
		NewSchemaRegistry(),
		Config{
			MaxRepairs:      maxRepairs,
			MaxOutputTokens: 1024,
			Temperature:     0,
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	return generator, mock
}

func responseStep(content string) model.MockStep {
	return model.MockStep{
		Chunks: []*schema.Message{testResponse(schema.AssistantMessage(content, nil), schema.FinishStop, nil)},
	}
}

// 1. 首次模型调用即成功。
func TestGenerateSuccess(t *testing.T) {
	generator, mock := newTestGenerator(
		t, 2,
		responseStep(
			`{"steps":["检查端口"],"priority":3}`,
		),
	)

	got, err := Generate[parserPlan](
		context.Background(),
		generator,
		"生成诊断计划",
	)
	if err != nil {
		t.Fatal(err)
	}

	want := parserPlan{
		Steps:    []string{"检查端口"},
		Priority: 3,
	}

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got=%+v, want=%+v", got, want)
	}

	if mock.CallCount() != 1 {
		t.Fatal("expected one model call")
	}

	request := mock.Requests()[0]

	if len(request.Options.Tools) != 0 {
		t.Fatal("structured generator should not provide tools")
	}

	if *request.Options.MaxTokens != 1024 {
		t.Fatal("unexpected output budget")
	}

	if !strings.Contains(
		request.Input[0].Content,
		`"priority"`,
	) {
		t.Fatal("system prompt does not contain schema")
	}
}

// 2. Schema 校验失败后成功纠错。
func TestGenerateRepair(t *testing.T) {
	generator, mock := newTestGenerator(
		t, 2,
		responseStep(
			`{"steps":[],"priority":10}`,
		),
		responseStep(
			`{"steps":["检查日志"],"priority":3}`,
		),
	)

	got, err := Generate[parserPlan](
		context.Background(),
		generator,
		"生成诊断计划",
	)
	if err != nil {
		t.Fatal(err)
	}

	if got.Priority != 3 ||
		len(got.Steps) != 1 ||
		got.Steps[0] != "检查日志" {
		t.Fatalf("unexpected result: %+v", got)
	}

	if mock.CallCount() != 2 {
		t.Fatalf(
			"calls=%d, want 2",
			mock.CallCount(),
		)
	}
}

// 3. 非法 JSON 也可以触发纠错。
func TestGenerateRepairInvalidJSON(t *testing.T) {
	generator, mock := newTestGenerator(
		t, 1,
		responseStep(`{"priority":}`),
		responseStep(
			`{"steps":["检查端口"],"priority":3}`,
		),
	)

	_, err := Generate[parserPlan](
		context.Background(),
		generator,
		"生成诊断计划",
	)
	if err != nil {
		t.Fatal(err)
	}

	if mock.CallCount() != 2 {
		t.Fatal("expected two model calls")
	}
}

// 4. 检查纠错历史是否正确传递。
func TestGenerateRepairHistory(t *testing.T) {
	const invalid = `{"steps":[],"priority":10}`

	generator, mock := newTestGenerator(
		t, 1,
		responseStep(invalid),
		responseStep(
			`{"steps":["检查端口"],"priority":3}`,
		),
	)

	_, err := Generate[parserPlan](
		context.Background(),
		generator,
		"生成诊断计划",
	)
	if err != nil {
		t.Fatal(err)
	}

	requests := mock.Requests()

	if len(requests) != 2 {
		t.Fatal("expected two requests")
	}

	if len(requests[0].Input) != 2 {
		t.Fatal("unexpected initial history")
	}

	history := requests[1].Input

	if len(history) != 4 {
		t.Fatalf(
			"history length=%d, want 4",
			len(history),
		)
	}

	if !reflect.DeepEqual(
		history[:2],
		requests[0].Input,
	) {
		t.Fatal("initial messages were modified")
	}

	if history[2].Role != schema.Assistant ||
		history[2].Content != invalid {
		t.Fatal("previous invalid output is missing")
	}

	if history[3].Role != schema.User {
		t.Fatal("feedback must be a user message")
	}

	feedback := history[3].Content

	if !strings.Contains(feedback, "/priority") ||
		!strings.Contains(feedback, "/steps") {
		t.Fatalf("unexpected feedback: %s", feedback)
	}
}

// 5. 纠错次数耗尽。
func TestGenerateRepairExhausted(t *testing.T) {
	const invalid = `{"steps":[],"priority":10}`

	generator, mock := newTestGenerator(
		t, 2,
		responseStep(invalid),
		responseStep(invalid),
		responseStep(invalid),
	)

	got, err := Generate[parserPlan](
		context.Background(),
		generator,
		"生成诊断计划",
	)

	if !errors.Is(err, ErrRepairExhausted) {
		t.Fatalf("unexpected error: %v", err)
	}

	if !errors.Is(err, ErrOutputValidation) {
		t.Fatal("last validation error was lost")
	}

	if !reflect.DeepEqual(got, parserPlan{}) {
		t.Fatal("expected zero value")
	}

	if mock.CallCount() != 3 {
		t.Fatalf(
			"calls=%d, want 3",
			mock.CallCount(),
		)
	}
}

// 6. 禁用纠错。
func TestGenerateWithoutRepair(t *testing.T) {
	generator, mock := newTestGenerator(
		t, 0,
		responseStep(`{"priority":}`),
	)

	_, err := Generate[parserPlan](
		context.Background(),
		generator,
		"生成诊断计划",
	)

	if !errors.Is(err, ErrRepairExhausted) {
		t.Fatalf("unexpected error: %v", err)
	}

	if !errors.Is(err, ErrInvalidJSON) {
		t.Fatal("original JSON error was lost")
	}

	if mock.CallCount() != 1 {
		t.Fatal("repair should be disabled")
	}
}

// 7. 模型调用失败不进行 Repair。
func TestGenerateModelError(t *testing.T) {
	modelErr := errors.New("provider unavailable")

	generator, mock := newTestGenerator(
		t, 2,
		model.MockStep{
			Err: modelErr,
		},
	)

	_, err := Generate[parserPlan](
		context.Background(),
		generator,
		"生成诊断计划",
	)

	if !errors.Is(err, modelErr) {
		t.Fatalf("unexpected error: %v", err)
	}

	if mock.CallCount() != 1 {
		t.Fatal("model errors should not trigger repair")
	}
}

// 8. Context 已取消时不调用模型。
func TestGenerateCanceled(t *testing.T) {
	generator, mock := newTestGenerator(
		t, 2,
		responseStep(`{}`),
	)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := Generate[parserPlan](
		ctx,
		generator,
		"生成诊断计划",
	)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("unexpected error: %v", err)
	}

	if mock.CallCount() != 0 {
		t.Fatal("model should not be called")
	}
}

// 9. 不正常的 FinishReason 不触发纠错。
func TestGenerateInvalidFinishReason(t *testing.T) {
	reasons := []schema.FinishReason{
		schema.FinishRefusal,
		schema.FinishLength,
		schema.FinishToolCalls,
		schema.FinishUnknown,
	}

	for _, reason := range reasons {
		t.Run(string(reason), func(t *testing.T) {
			generator, mock := newTestGenerator(
				t, 2,
				model.MockStep{
					Chunks: []*schema.Message{testResponse(schema.AssistantMessage(
						`{"steps":["检查端口"],"priority":3}`, nil,
					), reason, nil)},
				},
			)

			_, err := Generate[parserPlan](
				context.Background(),
				generator,
				"生成诊断计划",
			)

			if !errors.Is(err, ErrInvalidModelResponse) {
				t.Fatalf("unexpected error: %v", err)
			}

			if mock.CallCount() != 1 {
				t.Fatal("unexpected repair")
			}
		})
	}
}

// 10. 不允许结构化输出过程中发起工具调用。
func TestGenerateUnexpectedToolCall(t *testing.T) {
	generator, mock := newTestGenerator(
		t, 2,
		model.MockStep{
			Chunks: []*schema.Message{testResponse(&schema.Message{
				Role: schema.Assistant,
				ToolCalls: []schema.ToolCall{
					{ID: "call_001", Function: schema.FunctionCall{Name: "query_port", Arguments: `{"port":8090}`}},
				},
			}, schema.FinishStop, nil)},
		},
	)

	_, err := Generate[parserPlan](
		context.Background(),
		generator,
		"生成诊断计划",
	)

	if !errors.Is(err, ErrInvalidModelResponse) {
		t.Fatalf("unexpected error: %v", err)
	}

	if mock.CallCount() != 1 {
		t.Fatal("unexpected repair")
	}
}

// 11. 非法配置。
func TestNewGeneratorInvalidConfig(t *testing.T) {
	mock := model.NewMockModel()
	registry := NewSchemaRegistry()

	configs := []Config{
		{MaxRepairs: -1},
		{MaxOutputTokens: -1},
		{Temperature: -1},
		{Temperature: 3},
	}

	for _, config := range configs {
		_, err := NewGenerator(mock, registry, config)

		if err == nil {
			t.Fatalf(
				"expected error for config %+v",
				config,
			)
		}
	}

	if _, err := NewGenerator(nil, registry, Config{}); err == nil {
		t.Fatal("expected nil model error")
	}

	if _, err := NewGenerator(mock, nil, Config{}); err == nil {
		t.Fatal("expected nil registry error")
	}
}

func testResponse(msg *schema.Message, reason schema.FinishReason, usage *schema.TokenUsage) *schema.Message {
	msg.ResponseMeta = &schema.ResponseMeta{FinishReason: string(reason), Usage: usage}
	return msg
}
