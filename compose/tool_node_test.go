package compose

import (
	"context"
	"errors"
	"hino/components/model"
	"reflect"
	"testing"

	"hino/components/tool"
	"hino/schema"
)

type toolsNodeTestTool struct {
	name string
	run  func(context.Context, string) (string, error)
}

func (t *toolsNodeTestTool) Info(
	ctx context.Context,
) (*schema.ToolInfo, error) {
	return &schema.ToolInfo{
		Name:         t.name,
		ParallelSafe: true,
	}, nil
}

func (t *toolsNodeTestTool) InvokableRun(
	ctx context.Context,
	args string,
	opts ...tool.Option,
) (string, error) {
	return t.run(ctx, args)
}

var _ tool.InvokableTool = (*toolsNodeTestTool)(nil)

func newEchoTestTool() *toolsNodeTestTool {
	return &toolsNodeTestTool{
		name: "echo",
		run: func(
			ctx context.Context,
			args string,
		) (string, error) {
			return args, nil
		},
	}
}

func newTestToolCall(
	id, name, arguments string,
) schema.ToolCall {
	return schema.ToolCall{
		ID:   id,
		Type: "function",
		Function: schema.FunctionCall{
			Name:      name,
			Arguments: arguments,
		},
	}
}

func mustToolsNode(
	t *testing.T,
	tools ...tool.InvokableTool,
) *ToolsNode {
	t.Helper()

	node, err := NewToolNode(
		context.Background(),
		&ToolsNodeConfig{
			Tools: tools,
		},
	)

	if err != nil {
		t.Fatal(err)
	}

	return node
}

func TestToolsNodeInvoke(t *testing.T) {
	node := mustToolsNode(t, newEchoTestTool())

	calls := []schema.ToolCall{
		newTestToolCall(
			"call_1",
			"echo",
			`{"value":"first"}`,
		),
		newTestToolCall(
			"call_2",
			"echo",
			`{"value":"second"}`,
		),
	}

	input := schema.AssistantMessage("", calls)

	output, err := node.Invoke(
		context.Background(),
		input,
	)

	if err != nil {
		t.Fatal(err)
	}

	if len(output) != len(calls) {
		t.Fatalf(
			"expected %d messages, got %d",
			len(calls),
			len(output),
		)
	}

	for i, msg := range output {
		call := calls[i]

		if msg.Role != schema.Tool {
			t.Fatalf("unexpected role: %s", msg.Role)
		}

		if msg.ToolCallID != call.ID {
			t.Fatalf(
				"expected call ID %s, got %s",
				call.ID,
				msg.ToolCallID,
			)
		}

		if msg.ToolName != call.Function.Name {
			t.Fatalf(
				"unexpected tool name: %s",
				msg.ToolName,
			)
		}

		if msg.Content != call.Function.Arguments {
			t.Fatalf(
				"unexpected content: %s",
				msg.Content,
			)
		}
	}
}

func TestToolsNodeToolErrors(t *testing.T) {
	failedTool := &toolsNodeTestTool{
		name: "failed",
		run: func(
			ctx context.Context,
			args string,
		) (string, error) {
			return "", errors.New("internal failure")
		},
	}

	node := mustToolsNode(
		t,
		newEchoTestTool(),
		failedTool,
	)

	input := schema.AssistantMessage(
		"",
		[]schema.ToolCall{
			newTestToolCall("1", "echo", "{}"),
			newTestToolCall("2", "unknown", "{}"),
			newTestToolCall("3", "failed", "{}"),
		},
	)

	messages, err := node.Invoke(
		context.Background(),
		input,
	)

	// 单工具失败不应该导致整个节点失败。
	if err != nil {
		t.Fatal(err)
	}

	if len(messages) != 3 {
		t.Fatalf(
			"expected 3 results, got %d",
			len(messages),
		)
	}

	expected := []string{
		"{}",
		tool.ErrToolNotFound.Error(),
		"tool execution failed",
	}

	for i, want := range expected {
		if messages[i].Content != want {
			t.Fatalf(
				"message %d: expected %q, got %q",
				i,
				want,
				messages[i].Content,
			)
		}

		if messages[i].ToolCallID != input.ToolCalls[i].ID {
			t.Fatal("unexpected tool call ID")
		}
	}
}

func TestToolsNodeBatchError(t *testing.T) {
	node := mustToolsNode(t, newEchoTestTool())

	input := schema.AssistantMessage(
		"",
		[]schema.ToolCall{
			newTestToolCall("same", "echo", "{}"),
			newTestToolCall("same", "echo", "{}"),
		},
	)

	output, err := node.Invoke(
		context.Background(),
		input,
	)

	if !errors.Is(err, tool.ErrDuplicateCallID) {
		t.Fatalf("unexpected error: %v", err)
	}

	if output != nil {
		t.Fatal("expected nil output")
	}
}

func TestToolsNodeInvalidInput(t *testing.T) {
	node := mustToolsNode(t, newEchoTestTool())

	cases := map[string]*schema.Message{
		"nil":          nil,
		"user message": schema.UserMessage("hello"),
		"no tool calls": schema.AssistantMessage(
			"final answer",
			nil,
		),
		"wrong role with calls": {
			Role: schema.User,
			ToolCalls: []schema.ToolCall{
				newTestToolCall("1", "echo", "{}"),
			},
		},
	}

	for name, input := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := node.Invoke(
				context.Background(),
				input,
			)

			if err == nil {
				t.Fatal("expected error")
			}
		})
	}
}

func TestToolsNodeInvalidConfig(t *testing.T) {
	ctx := context.Background()

	if _, err := NewToolNode(ctx, nil); err == nil {
		t.Fatal("expected nil config error")
	}

	_, err := NewToolNode(
		ctx,
		&ToolsNodeConfig{
			Tools: []tool.InvokableTool{
				newEchoTestTool(),
				newEchoTestTool(),
			},
		},
	)

	if !errors.Is(err, tool.ErrDuplicateTool) {
		t.Fatalf("unexpected error: %v", err)
	}

	_, err = NewToolNode(
		ctx,
		&ToolsNodeConfig{
			ExecutorConfig: tool.ExecutorConfig{
				MaxConcurrent: -1,
			},
		},
	)

	if !errors.Is(err, tool.ErrInvalidConfig) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestToolsNodeAdapter(t *testing.T) {
	toolsNode := mustToolsNode(t, newEchoTestTool())

	node, err := newToolsNode(toolsNode)
	if err != nil {
		t.Fatal(err)
	}

	if node.inputType() !=
		reflect.TypeFor[*schema.Message]() {
		t.Fatal("unexpected input type")
	}

	if node.outputType() !=
		reflect.TypeFor[[]*schema.Message]() {
		t.Fatal("unexpected output type")
	}

	if _, err := newToolsNode(nil); err == nil {
		t.Fatal("expected nil node error")
	}

	if _, err := newToolsNode(&ToolsNode{}); err == nil {
		t.Fatal("expected empty executor error")
	}
}

type toolsNodeTestModel struct {
	nodeTestModel
}

func (m *toolsNodeTestModel) Generate(
	ctx context.Context,
	input []*schema.Message,
	opts ...model.Option,
) (*schema.Message, error) {
	return schema.AssistantMessage(
		"",
		[]schema.ToolCall{
			newTestToolCall(
				"call_1",
				"echo",
				`{"value":"hello"}`,
			),
		},
	), nil
}

var _ model.BaseChatModel = (*toolsNodeTestModel)(nil)

func TestToolsNodeGraphIntegration(t *testing.T) {
	ctx := context.Background()

	g := NewGraph[
		[]*schema.Message,
		[]*schema.Message,
	]()

	toolsNode := mustToolsNode(t, newEchoTestTool())

	graphMust(t, g.AddChatModelNode(
		"model",
		&toolsNodeTestModel{},
	))

	graphMust(t, g.AddToolsNode(
		"tools",
		toolsNode,
	))

	graphMust(t, g.AddEdge(START, "model"))
	graphMust(t, g.AddEdge("model", "tools"))
	graphMust(t, g.AddEdge("tools", END))

	r, err := g.Compile(ctx)
	graphMust(t, err)

	output, err := r.Invoke(
		ctx,
		[]*schema.Message{
			schema.UserMessage("hello"),
		},
	)

	graphMust(t, err)

	if len(output) != 1 {
		t.Fatalf(
			"expected one tool message, got %d",
			len(output),
		)
	}

	msg := output[0]

	if msg.Role != schema.Tool ||
		msg.ToolCallID != "call_1" ||
		msg.ToolName != "echo" ||
		msg.Content != `{"value":"hello"}` {
		t.Fatalf("unexpected message: %+v", msg)
	}
}

func TestToolsNodeInfos(t *testing.T) {
	node := mustToolsNode(t, newEchoTestTool())
	infos, err := node.ToolInfos(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(infos) != 1 || infos[0].Name != "echo" {
		t.Fatalf("unexpected tool infos: %+v", infos)
	}
	infos[0].Name = "modified"
	again, err := node.ToolInfos(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(again) != 1 || again[0].Name != "echo" {
		t.Fatal("tool info mutation leaked")
	}
}
