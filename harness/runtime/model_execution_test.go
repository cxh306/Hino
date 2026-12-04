package runtime

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"hino/components/model"
	"hino/components/tool"
	"hino/framework/callback"
	"hino/framework/middleware"
	"hino/schema"
)

func newExecutionTestAgent(
	t *testing.T,
	chatModel model.ChatModel,
	execution ModelExecutionConfig,
	budget int,
) *Agent {
	t.Helper()

	registry := tool.NewRegistry()

	base := newTestAgent(
		t,
		chatModel,
		registry,
		RunBudget{
			MaxModelCalls: budget,
			MaxToolCalls:  5,
		},
		8192,
	)

	config := base.config
	config.ModelExecution = execution

	agent, err := NewAgent(
		chatModel,
		registry,
		tool.ExecutorConfig{},
		base.contextMgr,
		base.schemaRegistry,
		config,
	)
	if err != nil {
		t.Fatal(err)
	}

	return agent
}

func allowModelRecovery(error) bool {
	return true
}

func TestModelExecutionRetry(t *testing.T) {
	transientErr := errors.New("temporary model error")

	chatModel := &scriptedModel{
		steps: []modelStep{
			{err: transientErr},
			{err: transientErr},
			{response: makeStopResponse("OK")},
		},
	}

	agent := newExecutionTestAgent(
		t,
		chatModel,
		ModelExecutionConfig{
			Retry: middleware.RetryConfig{
				MaxAttempts: 3,
				ShouldRetry: allowModelRecovery,
			},
		},
		5,
	)

	result, err := agent.Run(
		context.Background(),
		"retry-run",
		"Hello",
	)
	if err != nil {
		t.Fatal(err)
	}

	assertRunResult(t, result, RunSucceeded, 3, 0, 1)

	if result.Answer != "OK" {
		t.Fatalf("unexpected answer: %q", result.Answer)
	}

	if len(chatModel.requests) != 3 {
		t.Fatal("expected three model requests")
	}
}

func TestModelExecutionRetryBudget(t *testing.T) {
	transientErr := errors.New("temporary model error")

	chatModel := &scriptedModel{
		steps: []modelStep{
			{err: transientErr},
			{err: transientErr},
			{response: makeStopResponse("must not execute")},
		},
	}

	backup := &scriptedModel{
		steps: []modelStep{
			{response: makeStopResponse("must not execute")},
		},
	}

	agent := newExecutionTestAgent(
		t,
		chatModel,
		ModelExecutionConfig{
			Retry: middleware.RetryConfig{
				MaxAttempts: 5,
				ShouldRetry: allowModelRecovery,
			},
			FallbackModels: map[ModelPhase]model.ChatModel{
				PhaseReAct: backup,
			},
			ShouldFallback: allowModelRecovery,
		},
		2,
	)

	result, err := agent.Run(
		context.Background(),
		"retry-budget-run",
		"Hello",
	)

	if err == nil {
		t.Fatal("expected budget exceeded error")
	}

	if result.Status != RunBudgetExceeded {
		t.Fatalf("unexpected status: %s", result.Status)
	}

	if result.ModelCalls != 2 {
		t.Fatalf("want 2 calls, got %d", result.ModelCalls)
	}

	if len(chatModel.requests) != 2 {
		t.Fatal("retry bypassed model budget")
	}

	if len(backup.requests) != 0 {
		t.Fatal("fallback bypassed model budget")
	}
}

func TestModelExecutionFallback(t *testing.T) {
	primaryErr := errors.New("primary unavailable")

	primary := &scriptedModel{
		steps: []modelStep{
			{err: primaryErr},
			{err: primaryErr},
			{err: primaryErr},
		},
	}

	backup := &scriptedModel{
		steps: []modelStep{
			{response: makeStopResponse("backup answer")},
		},
	}

	agent := newExecutionTestAgent(
		t,
		primary,
		ModelExecutionConfig{
			Retry: middleware.RetryConfig{
				MaxAttempts: 3,
				ShouldRetry: allowModelRecovery,
			},
			FallbackModels: map[ModelPhase]model.ChatModel{
				PhaseReAct: backup,
			},
			ShouldFallback: allowModelRecovery,
		},
		5,
	)

	result, err := agent.Run(
		context.Background(),
		"fallback-run",
		"Hello",
	)
	if err != nil {
		t.Fatal(err)
	}

	assertRunResult(t, result, RunSucceeded, 4, 0, 1)

	if result.Answer != "backup answer" {
		t.Fatalf("unexpected answer: %q", result.Answer)
	}

	if len(primary.requests) != 3 {
		t.Fatal("expected three primary requests")
	}

	if len(backup.requests) != 1 {
		t.Fatal("expected one backup request")
	}

	if !reflect.DeepEqual(
		primary.requests[0],
		backup.requests[0],
	) {
		t.Fatal("fallback should receive the original request")
	}
}

func TestModelExecutionFallbackBudget(t *testing.T) {
	primary := &scriptedModel{
		steps: []modelStep{
			{err: errors.New("primary failed")},
		},
	}

	backup := &scriptedModel{
		steps: []modelStep{
			{response: makeStopResponse("must not execute")},
		},
	}

	agent := newExecutionTestAgent(
		t,
		primary,
		ModelExecutionConfig{
			FallbackModels: map[ModelPhase]model.ChatModel{
				PhaseReAct: backup,
			},
			ShouldFallback: allowModelRecovery,
		},
		1,
	)

	result, err := agent.Run(
		context.Background(),
		"fallback-budget-run",
		"Hello",
	)

	if err == nil {
		t.Fatal("expected budget exceeded error")
	}

	if result.Status != RunBudgetExceeded {
		t.Fatalf("unexpected status: %s", result.Status)
	}

	if result.ModelCalls != 1 {
		t.Fatalf("want 1 call, got %d", result.ModelCalls)
	}

	if len(backup.requests) != 0 {
		t.Fatal("backup must not be called")
	}
}

func TestModelExecutionBothFailed(t *testing.T) {
	primaryErr := errors.New("primary failed")
	backupErr := errors.New("backup failed")

	primary := &scriptedModel{
		steps: []modelStep{
			{err: primaryErr},
		},
	}

	backup := &scriptedModel{
		steps: []modelStep{
			{err: backupErr},
		},
	}

	agent := newExecutionTestAgent(
		t,
		primary,
		ModelExecutionConfig{
			FallbackModels: map[ModelPhase]model.ChatModel{
				PhaseReAct: backup,
			},
			ShouldFallback: allowModelRecovery,
		},
		5,
	)

	result, err := agent.Run(
		context.Background(),
		"both-failed-run",
		"Hello",
	)

	if !errors.Is(err, primaryErr) {
		t.Fatal("primary error was lost")
	}

	if !errors.Is(err, backupErr) {
		t.Fatal("backup error was lost")
	}

	if result.Status != RunFailed {
		t.Fatalf("unexpected status: %s", result.Status)
	}

	if result.ModelCalls != 2 {
		t.Fatalf("want 2 calls, got %d", result.ModelCalls)
	}
}

func TestModelExecutionNonRetryable(t *testing.T) {
	expectedErr := errors.New("non-retryable error")

	chatModel := &scriptedModel{
		steps: []modelStep{
			{err: expectedErr},
			{response: makeStopResponse("must not execute")},
		},
	}

	agent := newExecutionTestAgent(
		t,
		chatModel,
		ModelExecutionConfig{
			Retry: middleware.RetryConfig{
				MaxAttempts: 5,
				ShouldRetry: func(error) bool {
					return false
				},
			},
		},
		5,
	)

	result, err := agent.Run(
		context.Background(),
		"non-retryable-run",
		"Hello",
	)

	if !errors.Is(err, expectedErr) {
		t.Fatalf("unexpected error: %v", err)
	}

	if result.ModelCalls != 1 {
		t.Fatal("non-retryable error triggered retry")
	}
}

func TestModelExecutionCallback(t *testing.T) {
	chatModel := &scriptedModel{
		steps: []modelStep{
			{err: errors.New("temporary failure")},
			{response: makeStopResponse("OK")},
		},
	}

	var events []callback.Event

	agent := newExecutionTestAgent(
		t,
		chatModel,
		ModelExecutionConfig{
			Retry: middleware.RetryConfig{
				MaxAttempts: 2,
				ShouldRetry: allowModelRecovery,
			},
			Callbacks: []callback.Callback{
				func(ctx context.Context, event callback.Event) {
					events = append(events, event)
				},
			},
		},
		5,
	)

	_, err := agent.Run(
		context.Background(),
		"callback-run",
		"Hello",
	)
	if err != nil {
		t.Fatal(err)
	}

	expected := []callback.EventType{
		callback.EventStart,
		callback.EventError,
		callback.EventStart,
		callback.EventSuccess,
	}

	var actual []callback.EventType

	for _, event := range events {
		actual = append(actual, event.Type)

		if event.Component != "react.primary" {
			t.Fatalf("unexpected component: %s", event.Component)
		}
	}

	if !reflect.DeepEqual(actual, expected) {
		t.Fatalf("want %v, got %v", expected, actual)
	}
}

func TestModelExecutionTimeout(t *testing.T) {
	calls := 0

	chatModel := componentTestModelFunc(
		func(
			ctx context.Context,
			request schema.GenerateRequest,
		) (*schema.GenerateResponse, error) {
			calls++

			if _, ok := ctx.Deadline(); !ok {
				t.Error("expected model call deadline")
			}

			if calls == 1 {
				<-ctx.Done()

				return nil, ctx.Err()
			}

			return makeStopResponse("recovered"), nil
		},
	)

	agent := newExecutionTestAgent(
		t,
		chatModel,
		ModelExecutionConfig{
			Timeout: 20 * time.Millisecond,
			Retry: middleware.RetryConfig{
				MaxAttempts: 2,
				ShouldRetry: func(err error) bool {
					return errors.Is(
						err,
						context.DeadlineExceeded,
					)
				},
			},
		},
		5,
	)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		3*time.Second,
	)
	defer cancel()

	result, err := agent.Run(
		ctx,
		"timeout-run",
		"Hello",
	)
	if err != nil {
		t.Fatal(err)
	}

	assertRunResult(t, result, RunSucceeded, 2, 0, 1)

	if calls != 2 {
		t.Fatalf("want 2 calls, got %d", calls)
	}

	if result.Answer != "recovered" {
		t.Fatalf("unexpected answer: %q", result.Answer)
	}

	if ctx.Err() != nil {
		t.Fatal("parent context should still be valid")
	}
}

func TestModelExecutionCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	calls := 0

	chatModel := componentTestModelFunc(
		func(
			ctx context.Context,
			request schema.GenerateRequest,
		) (*schema.GenerateResponse, error) {
			calls++

			cancel()

			return nil, ctx.Err()
		},
	)

	backup := &scriptedModel{
		steps: []modelStep{
			{response: makeStopResponse("must not execute")},
		},
	}

	agent := newExecutionTestAgent(
		t,
		chatModel,
		ModelExecutionConfig{
			Retry: middleware.RetryConfig{
				MaxAttempts: 5,
				ShouldRetry: allowModelRecovery,
			},
			FallbackModels: map[ModelPhase]model.ChatModel{
				PhaseReAct: backup,
			},
			ShouldFallback: allowModelRecovery,
		},
		5,
	)

	result, err := agent.Run(ctx, "canceled-run", "Hello")

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("unexpected error: %v", err)
	}

	if result.Status != RunCanceled {
		t.Fatalf("unexpected status: %s", result.Status)
	}

	if calls != 1 || len(backup.requests) != 0 {
		t.Fatal("canceled run triggered model recovery")
	}
}

func TestModelExecutionEvents(t *testing.T) {
	chatModel := &scriptedModel{
		steps: []modelStep{
			{err: errors.New("temporary failure")},
			{response: makeStopResponse("OK")},
		},
	}

	agent := newExecutionTestAgent(
		t,
		chatModel,
		ModelExecutionConfig{
			Retry: middleware.RetryConfig{
				MaxAttempts: 2,
				ShouldRetry: allowModelRecovery,
			},
		},
		5,
	)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		3*time.Second,
	)
	defer cancel()

	events, results := agent.RunStream(
		ctx,
		"event-run",
		"Hello",
	)

	type eventRecord struct {
		Type EventType
		Call int
	}

	var actual []eventRecord

	for event := range events {
		switch event.Type {
		case EventModelStarted,
			EventModelFinished,
			EventModelFailed:

			actual = append(actual, eventRecord{
				Type: event.Type,
				Call: event.ModelCall,
			})

			if event.Phase != PhaseReAct {
				t.Errorf("unexpected phase: %s", event.Phase)
			}
		}
	}

	outcome, ok := <-results
	if !ok {
		t.Fatal("missing stream result")
	}

	if outcome.Err != nil {
		t.Fatal(outcome.Err)
	}

	expected := []eventRecord{
		{EventModelStarted, 1},
		{EventModelFailed, 1},
		{EventModelStarted, 2},
		{EventModelFinished, 2},
	}

	if !reflect.DeepEqual(actual, expected) {
		t.Fatalf("want %+v, got %+v", expected, actual)
	}

	assertRunResult(
		t,
		outcome.Result,
		RunSucceeded,
		2,
		0,
		1,
	)
}

func TestModelExecutionUsage(t *testing.T) {
	tests := []struct {
		name       string
		recover    bool
		wantStatus RunStatus
		wantCalls  int
		wantTokens int64
	}{
		{
			name:       "recovered",
			recover:    true,
			wantStatus: RunSucceeded,
			wantCalls:  2,
			wantTokens: 36,
		},
		{
			name:       "failed",
			recover:    false,
			wantStatus: RunFailed,
			wantCalls:  1,
			wantTokens: 12,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0

			chatModel := componentTestModelFunc(
				func(
					ctx context.Context,
					request schema.GenerateRequest,
				) (*schema.GenerateResponse, error) {
					calls++

					if calls == 1 {
						return &schema.GenerateResponse{
							Usage: schema.TokenUsage{
								InputTokens:  10,
								OutputTokens: 2,
							},
						}, errors.New("incomplete response")
					}

					response := makeStopResponse("OK")

					response.Usage = schema.TokenUsage{
						InputTokens:  20,
						OutputTokens: 4,
					}

					return response, nil
				},
			)

			agent := newExecutionTestAgent(
				t,
				chatModel,
				ModelExecutionConfig{
					Retry: middleware.RetryConfig{
						MaxAttempts: 2,
						ShouldRetry: func(error) bool {
							return tt.recover
						},
					},
				},
				5,
			)

			result, err := agent.Run(
				context.Background(),
				"usage-run",
				"Hello",
			)

			if tt.recover && err != nil {
				t.Fatal(err)
			}

			if !tt.recover && err == nil {
				t.Fatal("expected model error")
			}

			if result.Status != tt.wantStatus {
				t.Fatalf("unexpected status: %s", result.Status)
			}

			if result.ModelCalls != tt.wantCalls {
				t.Fatalf(
					"want %d calls, got %d",
					tt.wantCalls,
					result.ModelCalls,
				)
			}

			if result.Usage.TotalTokens() != tt.wantTokens {
				t.Fatalf(
					"want %d tokens, got %d",
					tt.wantTokens,
					result.Usage.TotalTokens(),
				)
			}
		})
	}
}

type executionStreamingModel struct {
	generateCalls int
	streamCalls   int
	err           error
}

var _ model.StreamingChatModel = (*executionStreamingModel)(nil)

func (m *executionStreamingModel) Generate(
	ctx context.Context,
	request schema.GenerateRequest,
) (*schema.GenerateResponse, error) {
	m.generateCalls++

	return makeStopResponse("unexpected synchronous call"), nil
}

func (m *executionStreamingModel) Stream(
	ctx context.Context,
	request schema.GenerateRequest,
	onTextDelta func(string) error,
) (*schema.GenerateResponse, error) {
	m.streamCalls++

	if onTextDelta != nil {
		if err := onTextDelta("partial output"); err != nil {
			return nil, err
		}
	}

	return nil, m.err
}

func TestModelExecutionStreamNoRecovery(t *testing.T) {
	expectedErr := errors.New("stream connection closed")

	primary := &executionStreamingModel{
		err: expectedErr,
	}

	backup := &scriptedModel{
		steps: []modelStep{
			{response: makeStopResponse("must not execute")},
		},
	}

	agent := newExecutionTestAgent(
		t,
		primary,
		ModelExecutionConfig{
			Retry: middleware.RetryConfig{
				MaxAttempts: 5,
				ShouldRetry: allowModelRecovery,
			},
			FallbackModels: map[ModelPhase]model.ChatModel{
				PhaseReAct: backup,
			},
			ShouldFallback: allowModelRecovery,
		},
		5,
	)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		3*time.Second,
	)
	defer cancel()

	events, results := agent.RunStream(
		ctx,
		"stream-no-recovery",
		"Hello",
	)

	var deltas []string
	failedEvents := 0

	for event := range events {
		switch event.Type {
		case EventTextDelta:
			deltas = append(deltas, event.Delta)

		case EventModelFailed:
			failedEvents++
		}
	}

	outcome, ok := <-results
	if !ok {
		t.Fatal("missing stream result")
	}

	if !errors.Is(outcome.Err, expectedErr) {
		t.Fatalf("unexpected error: %v", outcome.Err)
	}

	if outcome.Result.Status != RunFailed {
		t.Fatalf("unexpected status: %s", outcome.Result.Status)
	}

	if outcome.Result.ModelCalls != 1 {
		t.Fatal("stream should consume exactly one model call")
	}

	if primary.streamCalls != 1 {
		t.Fatal("stream should not be retried")
	}

	if primary.generateCalls != 0 {
		t.Fatal("stream should not fall back to synchronous call")
	}

	if len(backup.requests) != 0 {
		t.Fatal("stream should not invoke backup model")
	}

	if !reflect.DeepEqual(deltas, []string{"partial output"}) {
		t.Fatalf("unexpected text deltas: %v", deltas)
	}

	if failedEvents != 1 {
		t.Fatalf("want 1 failed event, got %d", failedEvents)
	}
}

func TestModelExecutionCompatibility(t *testing.T) {
	chatModel := &scriptedModel{
		steps: []modelStep{
			{response: makeStopResponse("OK")},
		},
	}

	agent := newExecutionTestAgent(
		t,
		chatModel,
		ModelExecutionConfig{},
		5,
	)

	result, err := agent.Run(
		context.Background(),
		"compatibility-run",
		"Hello",
	)
	if err != nil {
		t.Fatal(err)
	}

	assertRunResult(t, result, RunSucceeded, 1, 0, 1)

	if result.Answer != "OK" {
		t.Fatalf("unexpected answer: %q", result.Answer)
	}
}

func TestModelExecutionConfig(t *testing.T) {
	tests := []struct {
		name   string
		config ModelExecutionConfig
	}{
		{
			name: "negative timeout",
			config: ModelExecutionConfig{
				Timeout: -time.Second,
			},
		},
		{
			name: "negative attempts",
			config: ModelExecutionConfig{
				Retry: middleware.RetryConfig{
					MaxAttempts: -1,
				},
			},
		},
		{
			name: "negative backoff",
			config: ModelExecutionConfig{
				Retry: middleware.RetryConfig{
					Backoff: -time.Second,
				},
			},
		},
		{
			name: "invalid phase",
			config: ModelExecutionConfig{
				FallbackModels: map[ModelPhase]model.ChatModel{
					"unknown": &scriptedModel{},
				},
			},
		},
		{
			name: "nil model",
			config: ModelExecutionConfig{
				FallbackModels: map[ModelPhase]model.ChatModel{
					PhaseReAct: nil,
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.config.Validate(); err == nil {
				t.Fatal("expected invalid config error")
			}
		})
	}
}

func TestModelExecutionConfigClone(t *testing.T) {
	backup := &scriptedModel{}

	config := ModelExecutionConfig{
		FallbackModels: map[ModelPhase]model.ChatModel{
			PhaseReAct: backup,
		},
		Callbacks: []callback.Callback{
			func(context.Context, callback.Event) {},
		},
	}

	cloned := config.Clone()

	delete(config.FallbackModels, PhaseReAct)
	config.Callbacks[0] = nil

	if cloned.FallbackModels[PhaseReAct] != backup {
		t.Fatal("fallback map was modified")
	}

	if cloned.Callbacks[0] == nil {
		t.Fatal("callbacks slice was modified")
	}
}
