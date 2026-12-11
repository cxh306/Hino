package contextmgr

import (
	"errors"
	"reflect"
	"testing"

	"hino/harness/token"
	"hino/schema"
)

type MockCounter struct{}

func (m MockCounter) CountInput(
	request token.BudgetInput,
) int {
	return len(request.History)*10 +
		len(request.ToolInfo)*5
}

func newTestManager(t *testing.T, limit int) *Manager {
	t.Helper()

	manager, err := NewManager(
		MockCounter{},
		Budget{
			ContextWindow:  limit + 20,
			ReservedOutput: 20,
			SafetyMargin:   0,
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	return manager
}

func TestPrepareWithinBudget(t *testing.T) {
	manager := newTestManager(t, 100)

	request := token.BudgetInput{
		History: []*schema.Message{
			schema.SystemMessage("system"),
			schema.UserMessage("hello"),
		},
	}

	got, report, err := manager.Prepare(request)
	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(got.History, request.History) {
		t.Fatal("history should not be trimmed")
	}

	if report.OriginalTokens != 20 ||
		report.FinalTokens != 20 ||
		report.RemovedTurns != 0 ||
		report.RemovedMessages != 0 {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestPrepareTrimHistory(t *testing.T) {
	manager := newTestManager(t, 30)

	request := token.BudgetInput{
		History: []*schema.Message{
			schema.SystemMessage("system"),

			schema.UserMessage("first"),
			schema.AssistantMessage("answer1", nil),

			schema.UserMessage("second"),
			schema.AssistantMessage("answer2", nil),

			schema.UserMessage("third"),
		},
	}

	got, report, err := manager.Prepare(request)
	if err != nil {
		t.Fatal(err)
	}

	want := []*schema.Message{
		schema.SystemMessage("system"),
		schema.UserMessage("third"),
	}

	if !reflect.DeepEqual(got.History, want) {
		t.Fatalf("history=%+v, want=%+v", got.History, want)
	}

	if report.OriginalTokens != 60 ||
		report.FinalTokens != 20 ||
		report.RemovedTurns != 2 ||
		report.RemovedMessages != 4 {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestPrepareKeepLatestTurn(t *testing.T) {
	manager := newTestManager(t, 40)

	request := token.BudgetInput{
		History: []*schema.Message{
			schema.SystemMessage("system"),

			schema.UserMessage("old question"),
			schema.AssistantMessage("old answer", nil),

			schema.UserMessage("check port"),
			{
				Role: schema.Assistant,
				ToolCalls: []schema.ToolCall{
					{ID: "call_001", Function: schema.FunctionCall{Name: "query_port", Arguments: `{"port":8090}`}},
				},
			},
			schema.ToolMessage(`{"occupied":true}`, "call_001", schema.WithToolName("query_port")),
		},
	}

	got, report, err := manager.Prepare(request)
	if err != nil {
		t.Fatal(err)
	}

	want := append(
		[]*schema.Message{request.History[0]},
		request.History[3:]...,
	)

	if !reflect.DeepEqual(got.History, want) {
		t.Fatal("latest tool call chain was modified")
	}

	if report.RemovedTurns != 1 ||
		report.RemovedMessages != 2 ||
		report.FinalTokens != 40 {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestPrepareKeepTools(t *testing.T) {
	manager := newTestManager(t, 25)

	request := token.BudgetInput{
		History: []*schema.Message{
			schema.SystemMessage("system"),
			schema.UserMessage("old"),
			schema.AssistantMessage("answer", nil),
			schema.UserMessage("current"),
		},
		ToolInfo: []schema.ToolInfo{
			{
				Name:        "query_port",
				ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{}),
			},
		},
	}

	got, report, err := manager.Prepare(request)
	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(got.ToolInfo, request.ToolInfo) {
		t.Fatal("tool definitions were modified")
	}

	if report.FinalTokens != 25 {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestPrepareOutputBudget(t *testing.T) {
	manager := newTestManager(t, 100)

	request := token.BudgetInput{
		History: []*schema.Message{
			schema.UserMessage("hello"),
		},
	}

	got, report, err := manager.Prepare(request)
	if err != nil {
		t.Fatal(err)
	}

	if got.MaxOutputTokens != 20 ||
		report.ReservedOutput != 20 ||
		report.InputLimit != 100 {
		t.Fatalf("unexpected default budget: %+v", report)
	}

	request.MaxOutputTokens = 40

	got, report, err = manager.Prepare(request)
	if err != nil {
		t.Fatal(err)
	}

	if got.MaxOutputTokens != 40 ||
		report.ReservedOutput != 40 ||
		report.InputLimit != 80 {
		t.Fatalf("unexpected explicit budget: %+v", report)
	}
}

func TestPrepareOverflow(t *testing.T) {
	manager := newTestManager(t, 10)

	request := token.BudgetInput{
		History: []*schema.Message{
			schema.SystemMessage("system"),
			schema.UserMessage("old question"),
			schema.AssistantMessage("old answer", nil),
			schema.UserMessage("current question"),
		},
	}

	_, report, err := manager.Prepare(request)

	if !errors.Is(err, ErrContextOverflow) {
		t.Fatalf("want ErrContextOverflow, got %v", err)
	}

	if report.FinalTokens != 20 ||
		report.RemovedTurns != 1 ||
		report.RemovedMessages != 2 {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestPrepareIsolation(t *testing.T) {
	manager := newTestManager(t, 100)

	request := token.BudgetInput{
		History: []*schema.Message{
			schema.UserMessage("original"),
		},
		ToolInfo: []schema.ToolInfo{
			{
				Name:        "query_port",
				ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{}),
			},
		},
	}

	original := request.Clone()

	got, _, err := manager.Prepare(request)
	if err != nil {
		t.Fatal(err)
	}

	got.History[0].Content = "modified"
	got.ToolInfo[0].Name = "modified"
	got.ToolInfo[0].ParamsOneOf = schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{"changed": {Type: schema.String}})

	if !reflect.DeepEqual(request, original) {
		t.Fatal("original request was modified")
	}
}

func TestPrepareInvalidHistory(t *testing.T) {
	manager := newTestManager(t, 100)

	tests := []struct {
		name    string
		history []*schema.Message
	}{
		{
			name: "empty",
		},
		{
			name: "system_only",
			history: []*schema.Message{
				schema.SystemMessage("system"),
			},
		},
		{
			name: "assistant_without_user",
			history: []*schema.Message{
				schema.AssistantMessage("answer", nil),
			},
		},
		{
			name: "system_in_middle",
			history: []*schema.Message{
				schema.UserMessage("hello"),
				schema.SystemMessage("system"),
			},
		},
		{
			name: "unknown_role",
			history: []*schema.Message{
				{Role: "unknown"},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, err := manager.Prepare(
				token.BudgetInput{
					History: tt.history,
				},
			)

			if !errors.Is(err, ErrInvalidHistory) {
				t.Fatalf(
					"want ErrInvalidHistory, got %v",
					err,
				)
			}
		})
	}
}
