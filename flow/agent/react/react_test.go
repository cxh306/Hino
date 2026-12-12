package react

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"

	"hino/components/model"
	"hino/components/tool"
	"hino/compose"
	"hino/schema"
)

type echoTool struct{ calls atomic.Int32 }

func (t *echoTool) Info(context.Context) (*schema.ToolInfo, error) {
	return &schema.ToolInfo{Name: "echo", Desc: "Echo input"}, nil
}
func (t *echoTool) InvokableRun(ctx context.Context, args string, opts ...tool.Option) (string, error) {
	t.calls.Add(1)
	return args, nil
}
func step(msg *schema.Message) model.MockStep { return model.MockStep{Chunks: []*schema.Message{msg}} }
func call(id, name string) *schema.Message {
	return schema.AssistantMessage("", []schema.ToolCall{{ID: id, Type: "function", Function: schema.FunctionCall{Name: name, Arguments: `{"value":"hello"}`}}})
}
func answer(s string) model.MockStep { return step(schema.AssistantMessage(s, nil)) }
func mustAgent(t *testing.T, c AgentConfig) *Agent {
	t.Helper()
	a, err := NewAgent(context.Background(), &c)
	if err != nil {
		t.Fatal(err)
	}
	return a
}
func generate(a *Agent, s string) (*schema.Message, error) {
	return a.Generate(context.Background(), []*schema.Message{schema.UserMessage(s)})
}
func TestAgentMultiRoundAndIsolation(t *testing.T) {
	m := model.NewMockModel(step(call("1", "echo")), step(call("2", "echo")), answer("A"), step(call("3", "echo")), answer("B"))
	e := &echoTool{}
	a := mustAgent(t, AgentConfig{Model: m, ToolsConfig: compose.ToolsNodeConfig{Tools: []tool.InvokableTool{e}}, MaxStep: 5})
	if m.CallCount() != 0 {
		t.Fatal("executed during construction")
	}
	for _, prompt := range []string{"A", "B"} {
		out, err := generate(a, prompt)
		if err != nil || out.Content != prompt {
			t.Fatalf("%v %v", out, err)
		}
	}
	if e.calls.Load() != 3 {
		t.Fatal("wrong tool call count")
	}
	req := m.Requests()
	for i, want := range []int{1, 3, 5, 1, 3} {
		if len(req[i].Input) != want {
			t.Fatalf("round %d: %+v", i, req[i].Input)
		}
		if len(req[i].Options.Tools) != 1 || req[i].Options.Tools[0].Name != "echo" {
			t.Fatal("binding lost")
		}
		for j := 1; j < want; j += 2 {
			a, b := req[i].Input[j], req[i].Input[j+1]
			if a.Role != schema.Assistant || b.Role != schema.Tool || b.ToolCallID != a.ToolCalls[0].ID || b.Content != `{"value":"hello"}` {
				t.Fatal("invalid history")
			}
		}
	}
	if req[2].Input[0].Content != "A" || req[4].Input[0].Content != "B" {
		t.Fatal("history leaked")
	}
}
func TestAgentDirectAnswerAndBudget(t *testing.T) {
	m := model.NewMockModel(answer("direct"))
	a := mustAgent(t, AgentConfig{Model: m, MaxStep: 1})
	out, err := generate(a, "hello")
	if err != nil || out.Content != "direct" {
		t.Fatalf("%v %v", out, err)
	}
	m = model.NewMockModel(step(call("1", "echo")), step(call("2", "echo")))
	e := &echoTool{}
	a = mustAgent(t, AgentConfig{Model: m, MaxStep: 3, ToolsConfig: compose.ToolsNodeConfig{Tools: []tool.InvokableTool{e}}})
	if _, err = generate(a, "hello"); !errors.Is(err, compose.ErrMaxRunSteps) || e.calls.Load() != 1 {
		t.Fatalf("%v calls %d", err, e.calls.Load())
	}
}
func TestAgentUnknownToolRecovery(t *testing.T) {
	m := model.NewMockModel(step(call("1", "missing")), step(call("2", "echo")), answer("recovered"))
	e := &echoTool{}
	a := mustAgent(t, AgentConfig{Model: m, ToolsConfig: compose.ToolsNodeConfig{Tools: []tool.InvokableTool{e}}})
	out, err := generate(a, "hello")
	if err != nil || out.Content != "recovered" {
		t.Fatalf("%v %v", out, err)
	}
	if e.calls.Load() != 1 || m.CallCount() != 3 {
		t.Fatal("unexpected execution counts")
	}
	msg := m.Requests()[1].Input[2]
	if msg.Role != schema.Tool || msg.ToolCallID != "1" || msg.Content != tool.ErrToolNotFound.Error() {
		t.Fatalf("unexpected tool error feedback: %+v", msg)
	}
}
func TestAgentModifierAndBindingIsolation(t *testing.T) {
	m := model.NewMockModel(step(call("1", "echo")), answer("done"), answer("other"))
	a := mustAgent(t, AgentConfig{Model: m, ToolsConfig: compose.ToolsNodeConfig{Tools: []tool.InvokableTool{&echoTool{}}}, MessageModifier: func(ctx context.Context, input []*schema.Message) []*schema.Message {
		return append([]*schema.Message{schema.SystemMessage("persona")}, input...)
	}})
	b := mustAgent(t, AgentConfig{Model: m})
	if _, err := generate(a, "hello"); err != nil {
		t.Fatal(err)
	}
	if _, err := generate(b, "other"); err != nil {
		t.Fatal(err)
	}
	req := m.Requests()
	if len(req[0].Input) != 2 || len(req[1].Input) != 4 || len(req[2].Input) != 1 || len(req[2].Options.Tools) != 0 {
		t.Fatal("modifier or binding leaked")
	}
	s := newReactState(context.Background())
	h := newModelPreHandler(func(ctx context.Context, input []*schema.Message) []*schema.Message {
		input[0].Content = "changed"
		return input
	})
	out, err := h(context.Background(), []*schema.Message{schema.UserMessage("original")}, s)
	if err != nil || out[0].Content != "changed" || s.Messages[0].Content != "original" {
		t.Fatal("modifier mutated stored message")
	}
}
func TestAgentConcurrentRuns(t *testing.T) {
	m := model.NewMockModel(answer("ok"), answer("ok"), answer("ok"))
	a := mustAgent(t, AgentConfig{Model: m})
	for _, p := range []string{"a", "b", "c"} {
		t.Run(p, func(t *testing.T) {
			t.Parallel()
			out, err := generate(a, p)
			if err != nil || out.Content != "ok" {
				t.Fatalf("%v %v", out, err)
			}
		})
	}
	t.Cleanup(func() {
		for _, r := range m.Requests() {
			if len(r.Input) != 1 {
				t.Fatal("concurrent state leak")
			}
		}
		if m.CallCount() != 3 {
			t.Fatal("wrong call count")
		}
	})
}

type plainModel struct{ model.BaseChatModel }

func TestAgentInvalidConfigAndModelError(t *testing.T) {
	ctx := context.Background()
	m := model.NewMockModel()
	for _, c := range []*AgentConfig{nil, {}, {Model: m, MaxStep: -1}, {Model: &plainModel{m}, ToolsConfig: compose.ToolsNodeConfig{Tools: []tool.InvokableTool{&echoTool{}}}}} {
		if _, err := NewAgent(ctx, c); err == nil {
			t.Fatal("expected config error")
		}
	}
	expected := errors.New("model error")
	a := mustAgent(t, AgentConfig{Model: model.NewMockModel(model.MockStep{Err: expected})})
	if _, err := generate(a, "hello"); !errors.Is(err, expected) {
		t.Fatal(err)
	}
}

func TestAgentWithoutTools(t *testing.T) {
	m := model.NewMockModel(answer("hello"))
	a := mustAgent(t, AgentConfig{Model: &plainModel{m}})
	out, err := generate(a, "hi")
	if err != nil || out == nil || out.Content != "hello" {
		t.Fatalf("%v %v", out, err)
	}
}

func TestModelPostBranchInvalidOutput(t *testing.T) {
	for _, msg := range []*schema.Message{nil, schema.UserMessage("invalid")} {
		if _, err := modelPostBranchCondition(context.Background(), msg); err == nil {
			t.Fatal("expected invalid model output error")
		}
	}
}
