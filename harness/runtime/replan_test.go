package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"hino/components/tool"
)

func TestAgentReplanning(t *testing.T) {
	const feedback = "Check the correct port"
	const rejectedAnswer = "Port 8090 is free without evidence"
	const finalAnswer = "Port 8090 is occupied"

	handlerCalls := 0

	registry := newPortRegistry(
		t,
		func(
			ctx context.Context,
			input testPortInput,
		) (testPortOutput, error) {
			handlerCalls++

			return testPortOutput{
				Occupied: true,
			}, nil
		},
	)

	mock := &scriptedModel{
		steps: []modelStep{
			// 1. Planner
			{
				response: makeStopResponse(
					`{"steps":["Check port status"]}`,
				),
			},

			// 2. 第一次工具调用，参数非法。
			{
				response: makeToolResponse(
					makePortCall("call_001", 99999),
				),
			},

			// 3. 子任务错误地提前结束。
			{
				response: makeStopResponse(
					"Failed to obtain port status",
				),
			},

			// 4. 第一次 Synthesis。
			{
				response: makeStopResponse(rejectedAnswer),
			},

			// 5. 第一次 Verification 失败。
			{
				response: makeStopResponse(
					`{"passed":false,"feedback":"Check the correct port"}`,
				),
			},

			// 6. Replanner
			{
				response: makeStopResponse(
					`{"steps":["Check port 8090"]}`,
				),
			},

			// 7. 执行补充任务。
			{
				response: makeToolResponse(
					makePortCall("call_002", 8090),
				),
			},

			// 8. 补充任务完成。
			{
				response: makeStopResponse(finalAnswer),
			},

			// 9. 第二次 Synthesis。
			{
				response: makeStopResponse(finalAnswer),
			},

			// 10. 第二次 Verification 通过。
			{
				response: makeStopResponse(
					`{"passed":true,"feedback":"Evidence supports the answer"}`,
				),
			},
		},
	}

	agent := newTestAgent(
		t,
		mock,
		registry,
		RunBudget{
			MaxModelCalls: 15,
			MaxToolCalls:  10,
		},
		8192,
	)

	result, err := agent.RunPlanned(
		context.Background(),
		"run_001",
		"Check port 8090",
	)
	if err != nil {
		t.Fatal(err)
	}

	assertRunResult(
		t,
		result.RunResult,
		RunSucceeded,
		10,
		2,
		10,
	)

	if result.Answer != finalAnswer {
		t.Fatal("unexpected final answer")
	}

	if len(result.Replans) != 1 {
		t.Fatal("expected one replan")
	}

	if len(result.Completed) != 2 {
		t.Fatal("previous task results were lost")
	}

	if len(result.Verifications) != 2 {
		t.Fatal("expected two verifications")
	}

	if result.Verifications[0].Passed ||
		!result.Verifications[1].Passed {
		t.Fatal("unexpected verification results")
	}

	if handlerCalls != 1 {
		t.Fatalf(
			"handler calls=%d, want=1",
			handlerCalls,
		)
	}

	// 第一次工具调用失败。
	if !result.Steps[1].ToolResults[0].IsError {
		t.Fatal("first tool call should fail")
	}

	// 补充计划中的工具调用成功。
	if result.Steps[6].ToolResults[0].IsError {
		t.Fatal("second tool call should succeed")
	}

	// Replanner 必须获得验证反馈。
	replanRequest := mock.requests[5]
	replanPrompt := replanRequest.History[1].Content

	if !strings.Contains(replanPrompt, feedback) {
		t.Fatal("verification feedback was lost")
	}

	if !strings.Contains(
		replanPrompt,
		"Failed to obtain port status",
	) {
		t.Fatal("previous task report was lost")
	}

	// 第二次验证必须能够看到两次工具执行证据。
	verifyRequest := mock.requests[9]

	var input verificationInput

	if err := json.Unmarshal(
		[]byte(verifyRequest.History[1].Content),
		&input,
	); err != nil {
		t.Fatal(err)
	}

	if len(input.Evidence) != 2 {
		t.Fatal("expected two tool observations")
	}

	if !input.Evidence[0].Result.IsError ||
		input.Evidence[1].Result.IsError {
		t.Fatal("incorrect tool evidence")
	}

	// 未通过验证的候选答案不能进入 History。
	for _, message := range result.History {
		if message.Content == rejectedAnswer {
			t.Fatal("rejected answer entered history")
		}
	}

	if result.Usage.TotalTokens() != 1200 {
		t.Fatal("incorrect cumulative usage")
	}
}

func TestReplanLimit(t *testing.T) {
	mock := &scriptedModel{
		steps: []modelStep{
			// 初始计划
			{
				response: makeStopResponse(
					`{"steps":["Task A"]}`,
				),
			},
			{
				response: makeStopResponse("Task A report"),
			},
			{
				response: makeStopResponse("Candidate A"),
			},
			{
				response: makeStopResponse(
					`{"passed":false,"feedback":"Missing evidence"}`,
				),
			},

			// 补充计划
			{
				response: makeStopResponse(
					`{"steps":["Task B"]}`,
				),
			},
			{
				response: makeStopResponse("Task B report"),
			},
			{
				response: makeStopResponse("Candidate B"),
			},
			{
				response: makeStopResponse(
					`{"passed":false,"feedback":"Still missing evidence"}`,
				),
			},
		},
	}

	agent := newTestAgent(
		t,
		mock,
		tool.NewRegistry(),
		RunBudget{MaxModelCalls: 20},
		8192,
	)

	result, err := agent.RunPlanned(
		context.Background(),
		"run_001",
		"Complete the task",
	)

	if !errors.Is(err, ErrVerificationFailed) {
		t.Fatalf("unexpected error: %v", err)
	}

	assertRunResult(
		t,
		result.RunResult,
		RunFailed,
		8,
		0,
		8,
	)

	if len(result.Replans) != 1 {
		t.Fatal("replan limit exceeded")
	}

	if len(result.Verifications) != 2 {
		t.Fatal("expected two verifications")
	}

	if result.Answer != "" {
		t.Fatal("unverified answer must not be returned")
	}

	if len(mock.requests) != 8 {
		t.Fatal("unexpected additional model call")
	}
}

func TestReplanSharedBudget(t *testing.T) {
	mock := &scriptedModel{
		steps: []modelStep{
			{
				response: makeStopResponse(
					`{"steps":["Task A"]}`,
				),
			},
			{
				response: makeStopResponse("Task A report"),
			},
			{
				response: makeStopResponse("Candidate answer"),
			},
			{
				response: makeStopResponse(
					`{"passed":false,"feedback":"Retry task"}`,
				),
			},
		},
	}

	agent := newTestAgent(
		t,
		mock,
		tool.NewRegistry(),
		RunBudget{MaxModelCalls: 4},
		8192,
	)

	result, err := agent.RunPlanned(
		context.Background(),
		"run_001",
		"Complete task",
	)

	if !errors.Is(err, ErrModelBudgetExceeded) {
		t.Fatalf("unexpected error: %v", err)
	}

	assertRunResult(
		t,
		result.RunResult,
		RunBudgetExceeded,
		4,
		0,
		4,
	)

	if len(result.Replans) != 0 {
		t.Fatal("replanner bypassed budget")
	}

	if len(result.Completed) != 1 ||
		len(result.Verifications) != 1 {
		t.Fatal("previous execution records were lost")
	}

	if len(mock.requests) != 4 {
		t.Fatal("model budget was exceeded")
	}
}

func TestPlannedAgentVerifierError(t *testing.T) {
	modelErr := errors.New("verifier unavailable")

	mock := &scriptedModel{
		steps: []modelStep{
			{
				response: makeStopResponse(
					`{"steps":["Task A"]}`,
				),
			},
			{
				response: makeStopResponse("Task A report"),
			},
			{
				response: makeStopResponse("Candidate answer"),
			},
			{
				err: modelErr,
			},
		},
	}

	agent := newTestAgent(
		t,
		mock,
		tool.NewRegistry(),
		RunBudget{MaxModelCalls: 10},
		8192,
	)

	result, err := agent.RunPlanned(
		context.Background(),
		"run_001",
		"Complete task",
	)

	if !errors.Is(err, modelErr) {
		t.Fatalf("unexpected error: %v", err)
	}

	assertRunResult(
		t,
		result.RunResult,
		RunFailed,
		4,
		0,
		3,
	)

	if len(result.Replans) != 0 ||
		len(result.Verifications) != 0 {
		t.Fatal("verifier error triggered replanning")
	}

	if len(result.Completed) != 1 {
		t.Fatal("completed task report was lost")
	}
}
