package runtime

import (
	"context"
	"errors"
	"testing"
	"time"

	"hino/components/tool"
	"hino/framework/callback"
	"hino/framework/compose"
	"hino/framework/middleware"
	"hino/framework/runnable"
	"hino/schema"
)

func TestAdaptAgent(t *testing.T) {
	chatModel := &scriptedModel{
		steps: []modelStep{
			{
				response: makeToolResponse(
					makePortCall("call-1", 8080),
				),
			},
			{
				response: makeStopResponse("Port 8080 is occupied"),
			},
		},
	}

	registry := newPortRegistry(t, successfulPortHandler)

	agent := newTestAgent(
		t,
		chatModel,
		registry,
		RunBudget{
			MaxModelCalls: 5,
			MaxToolCalls:  5,
		},
		8192,
	)

	component := AdaptAgent(agent)

	result, err := component.Invoke(
		context.Background(),
		RunInput{
			RunID: "run-001",
			Goal:  "Check port 8080",
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	assertRunResult(t, result, RunSucceeded, 2, 1, 2)

	if result.Answer != "Port 8080 is occupied" {
		t.Fatalf("unexpected answer: %q", result.Answer)
	}

	if result.RunID != "run-001" {
		t.Fatalf("unexpected run ID: %s", result.RunID)
	}

	if result.Usage.InputTokens <= 0 {
		t.Fatal("expected input token usage")
	}

	if result.Usage.OutputTokens <= 0 {
		t.Fatal("expected output token usage")
	}

	if len(result.Steps[0].ToolResults) != 1 {
		t.Fatal("expected one tool result")
	}
}

func TestAdaptPlannedAgent(t *testing.T) {
	chatModel := &scriptedModel{
		steps: []modelStep{
			{
				response: makeStopResponse(
					`{"steps":["Check port 8080"]}`,
				),
			},
			{
				response: makeToolResponse(
					makePortCall("call-1", 8080),
				),
			},
			{
				response: makeStopResponse(
					"Port 8080 is occupied",
				),
			},
			{
				response: makeStopResponse(
					"The service cannot start because port 8080 is occupied",
				),
			},
			{
				response: makeStopResponse(
					`{"passed":true,"feedback":""}`,
				),
			},
		},
	}

	registry := newPortRegistry(t, successfulPortHandler)

	agent := newTestAgent(
		t,
		chatModel,
		registry,
		RunBudget{
			MaxModelCalls: 10,
			MaxToolCalls:  5,
		},
		8192,
	)

	component := AdaptPlannedAgent(agent)

	result, err := component.Invoke(
		context.Background(),
		RunInput{
			RunID: "planned-001",
			Goal:  "Analyze service startup failure",
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	assertRunResult(
		t,
		result.RunResult,
		RunSucceeded,
		5,
		1,
		5,
	)

	if result.RunID != "planned-001" {
		t.Fatalf("unexpected run ID: %s", result.RunID)
	}

	if len(result.Plan.Steps) != 1 {
		t.Fatalf("unexpected plan: %+v", result.Plan)
	}

	if len(result.Completed) != 1 {
		t.Fatalf(
			"want 1 completed task, got %d",
			len(result.Completed),
		)
	}

	if len(result.Verifications) != 1 {
		t.Fatal("expected one verification")
	}

	if !result.Verifications[0].Passed {
		t.Fatal("expected verification to pass")
	}

	if len(result.Replans) != 0 {
		t.Fatal("unexpected replan")
	}

	expected := "The service cannot start because port 8080 is occupied"

	if result.Answer != expected {
		t.Fatalf("want %q, got %q", expected, result.Answer)
	}
}

func TestAdaptAgentRunID(t *testing.T) {
	chatModel := &scriptedModel{
		steps: []modelStep{
			{
				response: makeStopResponse("OK"),
			},
		},
	}

	agent := newTestAgent(
		t,
		chatModel,
		tool.NewRegistry(),
		RunBudget{
			MaxModelCalls: 5,
			MaxToolCalls:  5,
		},
		8192,
	)

	component := AdaptAgent(agent)

	input := RunInput{
		RunID: "custom-run-id",
		Goal:  "Hello",
	}

	result, err := component.Invoke(
		context.Background(),
		input,
	)
	if err != nil {
		t.Fatal(err)
	}

	if result.RunID != input.RunID {
		t.Fatalf(
			"want run ID %q, got %q",
			input.RunID,
			result.RunID,
		)
	}
}

func TestAdaptAgentError(t *testing.T) {
	expectedErr := errors.New("model unavailable")

	chatModel := &scriptedModel{
		steps: []modelStep{
			{
				response: makeToolResponse(
					makePortCall("call-1", 8080),
				),
			},
			{
				err: expectedErr,
			},
		},
	}

	registry := newPortRegistry(t, successfulPortHandler)

	agent := newTestAgent(
		t,
		chatModel,
		registry,
		RunBudget{
			MaxModelCalls: 5,
			MaxToolCalls:  5,
		},
		8192,
	)

	component := AdaptAgent(agent)

	result, err := component.Invoke(
		context.Background(),
		RunInput{
			RunID: "failed-run",
			Goal:  "Check port 8080",
		},
	)

	if !errors.Is(err, expectedErr) {
		t.Fatalf("want %v, got %v", expectedErr, err)
	}

	if result.Status != RunFailed {
		t.Fatalf("want RunFailed, got %s", result.Status)
	}

	if result.RunID != "failed-run" {
		t.Fatalf("unexpected run ID: %s", result.RunID)
	}

	if result.ModelCalls != 2 {
		t.Fatalf("want 2 model calls, got %d", result.ModelCalls)
	}

	if result.ToolCalls != 1 {
		t.Fatalf("want 1 tool call, got %d", result.ToolCalls)
	}

	if len(result.Steps) == 0 {
		t.Fatal("execution steps were lost")
	}

	if len(result.History) == 0 {
		t.Fatal("execution history was lost")
	}

	if result.Usage.TotalTokens() <= 0 {
		t.Fatal("token usage was lost")
	}

	if result.Error == "" {
		t.Fatal("expected error information")
	}
}

type componentTestModelFunc func(
	ctx context.Context,
	request schema.GenerateRequest,
) (*schema.GenerateResponse, error)

func (f componentTestModelFunc) Generate(
	ctx context.Context,
	request schema.GenerateRequest,
) (*schema.GenerateResponse, error) {
	return f(ctx, request)
}

func TestAdaptAgentContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	chatModel := componentTestModelFunc(
		func(
			received context.Context,
			request schema.GenerateRequest,
		) (*schema.GenerateResponse, error) {
			if received != ctx {
				t.Error("model received a different context")
			}

			cancel()

			return nil, received.Err()
		},
	)

	agent := newTestAgent(
		t,
		chatModel,
		tool.NewRegistry(),
		RunBudget{
			MaxModelCalls: 5,
			MaxToolCalls:  5,
		},
		8192,
	)

	component := AdaptAgent(agent)

	result, err := component.Invoke(
		ctx,
		RunInput{
			RunID: "canceled-run",
			Goal:  "Hello",
		},
	)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("want context.Canceled, got %v", err)
	}

	if result.Status != RunCanceled {
		t.Fatalf("want RunCanceled, got %s", result.Status)
	}
}

func TestAdaptAgentReusable(t *testing.T) {
	chatModel := &scriptedModel{
		steps: []modelStep{
			{
				response: makeStopResponse("First answer"),
			},
			{
				response: makeStopResponse("Second answer"),
			},
		},
	}

	agent := newTestAgent(
		t,
		chatModel,
		tool.NewRegistry(),
		RunBudget{
			MaxModelCalls: 1,
			MaxToolCalls:  1,
		},
		8192,
	)

	component := AdaptAgent(agent)

	first, err := component.Invoke(
		context.Background(),
		RunInput{
			RunID: "run-001",
			Goal:  "First question",
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	second, err := component.Invoke(
		context.Background(),
		RunInput{
			RunID: "run-002",
			Goal:  "Second question",
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	assertRunResult(t, first, RunSucceeded, 1, 0, 1)
	assertRunResult(t, second, RunSucceeded, 1, 0, 1)

	if first.RunID != "run-001" {
		t.Fatalf("unexpected first run ID: %s", first.RunID)
	}

	if second.RunID != "run-002" {
		t.Fatalf("unexpected second run ID: %s", second.RunID)
	}

	if first.Answer != "First answer" {
		t.Fatalf("unexpected first answer: %q", first.Answer)
	}

	if second.Answer != "Second answer" {
		t.Fatalf("unexpected second answer: %q", second.Answer)
	}

	for _, message := range second.History {
		if message.Content == "First question" ||
			message.Content == "First answer" {
			t.Fatal("history leaked from previous run")
		}
	}
}

func TestAdaptAgentComposition(t *testing.T) {
	chatModel := &scriptedModel{
		steps: []modelStep{
			{
				response: makeStopResponse("Port 8080 is occupied"),
			},
		},
	}

	agent := newTestAgent(
		t,
		chatModel,
		tool.NewRegistry(),
		RunBudget{
			MaxModelCalls: 5,
			MaxToolCalls:  5,
		},
		8192,
	)

	extractAnswer := runnable.RunnableFunc[RunResult, string](
		func(
			ctx context.Context,
			result RunResult,
		) (string, error) {
			return result.Answer, nil
		},
	)

	var component runnable.Runnable[RunInput, string] = compose.Then(
		AdaptAgent(agent),
		extractAnswer,
	)

	answer, err := component.Invoke(
		context.Background(),
		RunInput{
			RunID: "chain-run",
			Goal:  "Check port 8080",
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	if answer != "Port 8080 is occupied" {
		t.Fatalf("unexpected answer: %q", answer)
	}
}

func TestAdaptAgentMiddleware(t *testing.T) {
	t.Run("callback", func(t *testing.T) {
		chatModel := &scriptedModel{
			steps: []modelStep{
				{
					response: makeStopResponse("OK"),
				},
			},
		}

		agent := newTestAgent(
			t,
			chatModel,
			tool.NewRegistry(),
			RunBudget{
				MaxModelCalls: 5,
				MaxToolCalls:  5,
			},
			8192,
		)

		var events []callback.Event

		component := middleware.Wrap(
			AdaptAgent(agent),
			callback.WithCallback[RunInput, RunResult](
				"diagnosis_agent",
				func(ctx context.Context, event callback.Event) {
					events = append(events, event)
				},
			),
		)

		result, err := component.Invoke(
			context.Background(),
			RunInput{
				RunID: "callback-run",
				Goal:  "Hello",
			},
		)
		if err != nil {
			t.Fatal(err)
		}

		if result.Answer != "OK" {
			t.Fatalf("unexpected answer: %q", result.Answer)
		}

		if len(events) != 2 {
			t.Fatalf("want 2 events, got %d", len(events))
		}

		if events[0].Type != callback.EventStart {
			t.Fatal("expected start event")
		}

		if events[1].Type != callback.EventSuccess {
			t.Fatal("expected success event")
		}

		for _, event := range events {
			if event.Component != "diagnosis_agent" {
				t.Fatalf("unexpected component: %s", event.Component)
			}
		}
	})

	t.Run("timeout", func(t *testing.T) {
		chatModel := componentTestModelFunc(
			func(
				ctx context.Context,
				request schema.GenerateRequest,
			) (*schema.GenerateResponse, error) {
				<-ctx.Done()

				return nil, ctx.Err()
			},
		)

		agent := newTestAgent(
			t,
			chatModel,
			tool.NewRegistry(),
			RunBudget{
				MaxModelCalls: 5,
				MaxToolCalls:  5,
			},
			8192,
		)

		component := middleware.Wrap(
			AdaptAgent(agent),
			middleware.WithTimeout[RunInput, RunResult](
				10*time.Millisecond,
			),
		)

		ctx, cancel := context.WithTimeout(
			context.Background(),
			3*time.Second,
		)
		defer cancel()

		result, err := component.Invoke(
			ctx,
			RunInput{
				RunID: "timeout-run",
				Goal:  "Hello",
			},
		)

		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf(
				"want context.DeadlineExceeded, got %v",
				err,
			)
		}

		if result.Status != RunCanceled {
			t.Fatalf(
				"want RunCanceled, got %s",
				result.Status,
			)
		}

		if ctx.Err() != nil {
			t.Fatal("parent context should not be canceled")
		}
	})
}
