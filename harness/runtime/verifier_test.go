package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"hino/components/tool"
	"hino/schema"
)

func TestVerifierEvidence(t *testing.T) {
	mock := &scriptedModel{
		steps: []modelStep{
			{
				response: makeStopResponse(
					`{"passed":false,"feedback":"Invalid port"}`,
				),
			},
		},
	}

	agent := newTestAgent(
		t,
		mock,
		tool.NewRegistry(),
		RunBudget{MaxModelCalls: 5},
		8192,
	)

	state, err := agent.startRun(
		"run_001",
		"Check port",
	)
	if err != nil {
		t.Fatal(err)
	}

	// 构造一个未执行的 ToolCall。
	unexecuted := makeToolResponse(
		makePortCall("call_001", 8090),
	)

	if err := state.RecordStep(StepRecord{
		Message:      unexecuted.Message,
		FinishReason: schema.FinishToolCalls,
	}); err != nil {
		t.Fatal(err)
	}

	// 构造一个实际获得了错误结果的 ToolCall。
	executed := makeToolResponse(
		makePortCall("call_002", 99999),
	)

	if err := state.RecordStep(StepRecord{
		Message:      executed.Message,
		FinishReason: schema.FinishToolCalls,
		ToolResults: []schema.ToolResult{
			{
				CallID:  "call_002",
				Name:    "query_port",
				Content: "invalid port",
				IsError: true,
			},
		},
	}); err != nil {
		t.Fatal(err)
	}

	verification, err := agent.verify(
		context.Background(),
		state,
		"Check port",
		"The port is free",
	)
	if err != nil {
		t.Fatal(err)
	}

	if verification.Passed {
		t.Fatal("expected verification failure")
	}

	request := mock.requests[0]

	if len(request.ToolInfo) != 0 {
		t.Fatal("verifier must not execute tools")
	}

	if request.ResponseFormat == nil ||
		request.ResponseFormat.Name != "verification" {
		t.Fatal("missing verification schema")
	}

	var input verificationInput

	if err := json.Unmarshal(
		[]byte(request.History[1].Content),
		&input,
	); err != nil {
		t.Fatal(err)
	}

	// 未执行的 ToolCall 不能作为证据。
	if len(input.Evidence) != 1 {
		t.Fatalf(
			"evidence count=%d, want=1",
			len(input.Evidence),
		)
	}

	evidence := input.Evidence[0]

	if evidence.Call.ID != "call_002" ||
		evidence.Call.Arguments != `{"port":99999}` ||
		!evidence.Result.IsError ||
		evidence.Result.Content != "invalid port" {
		t.Fatalf("incorrect evidence: %+v", evidence)
	}

	if input.Goal != "Check port" ||
		input.Answer != "The port is free" {
		t.Fatal("missing verification context")
	}
}

func TestVerifierError(t *testing.T) {
	tests := []string{
		`invalid json`,
		`{"passed":"false","feedback":"wrong type"}`,
		`{"passed":false}`,
		`{"passed":false,"feedback":" "}`,
	}

	for _, raw := range tests {
		t.Run(raw, func(t *testing.T) {
			mock := &scriptedModel{
				steps: []modelStep{
					{
						response: makeStopResponse(raw),
					},
				},
			}

			agent := newTestAgent(
				t,
				mock,
				tool.NewRegistry(),
				RunBudget{MaxModelCalls: 5},
				8192,
			)

			state, err := agent.startRun(
				"run_001",
				"Check port",
			)
			if err != nil {
				t.Fatal(err)
			}

			_, err = agent.verify(
				context.Background(),
				state,
				"Check port",
				"answer",
			)

			if !errors.Is(err, ErrInvalidVerification) {
				t.Fatalf("unexpected error: %v", err)
			}

			result := state.Snapshot()

			if result.ModelCalls != 1 ||
				len(result.Steps) != 1 ||
				result.Usage.TotalTokens() != 120 {
				t.Fatal("verification usage was lost")
			}
		})
	}
}
