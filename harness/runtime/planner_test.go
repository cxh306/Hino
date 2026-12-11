package runtime

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"hino/schema"
)

func TestCreatePlan(t *testing.T) {
	mock := &scriptedModel{
		steps: []modelStep{
			{
				response: makeStopResponse(
					`{"steps":["Read config","Check port"]}`,
				),
			},
		},
	}

	registry := newPortRegistry(
		t,
		successfulPortHandler,
	)

	agent := newTestAgent(
		t,
		mock,
		registry,
		RunBudget{
			MaxModelCalls: 5,
			MaxToolCalls:  10,
		},
		8192,
	)

	state, err := agent.startRun(
		"run_001",
		"Diagnose server startup failure",
	)
	if err != nil {
		t.Fatal(err)
	}

	toolInfos, err := registry.Infos(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	plan, err := agent.createPlan(
		context.Background(),
		state,
		"Diagnose server startup failure",
		toolInfos,
		PhasePlanning,
	)
	if err != nil {
		t.Fatal(err)
	}

	want := Plan{
		Steps: []string{
			"Read config",
			"Check port",
		},
	}

	if !reflect.DeepEqual(plan, want) {
		t.Fatalf("got=%+v, want=%+v", plan, want)
	}

	request := mock.requests[0]

	// Planner 知道有哪些工具，但不能执行工具。
	if len(request.Options.Tools) != 0 {
		t.Fatal("planner must not execute tools")
	}

	if !strings.Contains(
		request.Input[0].Content,
		"query_port",
	) {
		t.Fatal("missing tool description")
	}

	// 使用原生 Structured Output。
	if request.ResponseFormat == nil ||
		!request.ResponseFormat.Strict {
		t.Fatal("missing structured output config")
	}

	result := state.Snapshot()

	if result.ModelCalls != 1 ||
		result.ToolCalls != 0 {
		t.Fatal("incorrect budget consumption")
	}

	if result.Usage.TotalTokens() != 120 {
		t.Fatal("incorrect usage")
	}

	if len(result.Steps) != 1 {
		t.Fatal("planner response was not recorded")
	}

	// Planner 不应该结束整个 Run。
	if result.Status != RunRunning {
		t.Fatal("planner terminated the run")
	}

	// Planner 的 JSON 输出不能污染 ReAct History。
	for _, message := range result.History {
		if message.Role == schema.Assistant {
			t.Fatal("planner output entered history")
		}
	}
}
