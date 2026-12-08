package runtime

import (
	"context"
	"errors"
	"testing"

	"hino/components/model"
	"hino/framework/middleware"
)

func TestObservabilityRetriesAndFallback(t *testing.T) {
	primary := &scriptedModel{steps: []modelStep{{err: errors.New("temporary")}, {err: errors.New("temporary")}}}
	backup := &scriptedModel{steps: []modelStep{{response: makeStopResponse("OK")}}}
	a := newExecutionTestAgent(t, primary, ModelExecutionConfig{
		Retry:          middleware.RetryConfig{MaxAttempts: 2, ShouldRetry: allowModelRecovery},
		FallbackModels: map[ModelPhase]model.ChatModel{PhaseReAct: backup}, ShouldFallback: allowModelRecovery,
	}, 3)
	r, err := a.Run(context.Background(), "observed", "hello")
	if err != nil {
		t.Fatal(err)
	}
	assertRunResult(t, r, RunSucceeded, 3, 0, 1)
	m := r.Metrics()
	if m.ObservedModelAttempts != 3 || m.FailedModelAttempts != 2 || m.FallbackAttempts != 1 {
		t.Fatalf("metrics: %+v", m)
	}
	for i, attempt := range r.ModelAttempts {
		if attempt.ModelCall != i+1 || attempt.Phase != PhaseReAct || attempt.Duration < 0 || attempt.Failed != (i < 2) {
			t.Fatalf("attempt: %+v", attempt)
		}
	}
	if r.ModelAttempts[2].Usage != r.Usage {
		t.Fatal("usage not recorded on successful attempt")
	}
}

func TestObservabilityToolErrors(t *testing.T) {
	registry := newPortRegistry(t, func(context.Context, testPortInput) (testPortOutput, error) {
		return testPortOutput{}, errors.New("handler failed")
	})
	mock := &scriptedModel{steps: []modelStep{
		{response: makeToolResponse(makePortCall("call-1", 8080))},
		{response: makeStopResponse("tool failed")},
	}}
	a := newTestAgent(t, mock, registry, RunBudget{MaxModelCalls: 2, MaxToolCalls: 1}, 8192)
	r, err := a.Run(context.Background(), "observed-tool", "check port")
	if err != nil {
		t.Fatal(err)
	}
	m := r.Metrics()
	if m.ObservedToolBatches != 1 || m.FailedToolBatches != 0 || m.RequestedTools != 1 || m.ReturnedTools != 1 || m.ToolErrors != 1 {
		t.Fatalf("metrics: %+v", m)
	}
	if r.ToolBatches[0].ModelCall != 1 || r.ToolBatches[0].Phase != PhaseReAct {
		t.Fatalf("batch: %+v", r.ToolBatches[0])
	}
}

func TestObservabilityFailedRun(t *testing.T) {
	mock := &scriptedModel{steps: []modelStep{{err: errors.New("unavailable")}}}
	a := newExecutionTestAgent(t, mock, ModelExecutionConfig{}, 1)
	r, err := a.Run(context.Background(), "observed-failure", "hello")
	if err == nil {
		t.Fatal("expected model failure")
	}
	assertRunResult(t, r, RunFailed, 1, 0, 0)
	if m := r.Metrics(); m.ObservedModelAttempts != 1 || m.FailedModelAttempts != 1 {
		t.Fatalf("metrics: %+v", m)
	}
}
