package runtime

import (
	"context"
	"errors"
	"testing"
	"time"

	"hino/components/model"
	"hino/components/tool"
	"hino/schema"
)

func TestPhaseModelRouterDefault(t *testing.T) {
	defaultModel := &scriptedModel{}

	router, err := NewPhaseModelRouter(defaultModel, nil)
	if err != nil {
		t.Fatal(err)
	}

	phases := []ModelPhase{
		PhaseReAct,
		PhasePlanning,
		PhaseTask,
		PhaseSynthesis,
		PhaseVerify,
		PhaseReplan,
	}

	for _, phase := range phases {
		t.Run(string(phase), func(t *testing.T) {
			chatModel, err := router.Resolve(phase)
			if err != nil {
				t.Fatal(err)
			}

			if chatModel != defaultModel {
				t.Fatal("expected default model")
			}
		})
	}
}

func TestPhaseModelRouterOverride(t *testing.T) {
	lightweight := &scriptedModel{}
	strong := &scriptedModel{}

	router, err := NewPhaseModelRouter(
		lightweight,
		map[ModelPhase]model.ChatModel{
			PhasePlanning: strong,
			PhaseVerify:   strong,
			PhaseReplan:   strong,
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		phase ModelPhase
		want  model.ChatModel
	}{
		{PhaseReAct, lightweight},
		{PhasePlanning, strong},
		{PhaseTask, lightweight},
		{PhaseSynthesis, lightweight},
		{PhaseVerify, strong},
		{PhaseReplan, strong},
	}

	for _, tt := range tests {
		t.Run(string(tt.phase), func(t *testing.T) {
			chatModel, err := router.Resolve(tt.phase)
			if err != nil {
				t.Fatal(err)
			}

			if chatModel != tt.want {
				t.Fatalf("unexpected model for phase %s", tt.phase)
			}
		})
	}
}

func TestPhaseModelRouterInvalidPhase(t *testing.T) {
	defaultModel := &scriptedModel{}

	t.Run("invalid configuration", func(t *testing.T) {
		router, err := NewPhaseModelRouter(
			defaultModel,
			map[ModelPhase]model.ChatModel{
				ModelPhase("unknown"): &scriptedModel{},
			},
		)

		if !errors.Is(err, ErrInvalidPhase) {
			t.Fatalf("want ErrInvalidPhase, got %v", err)
		}

		if router != nil {
			t.Fatal("expected nil router")
		}
	})

	t.Run("invalid resolution", func(t *testing.T) {
		router, err := NewPhaseModelRouter(defaultModel, nil)
		if err != nil {
			t.Fatal(err)
		}

		for _, phase := range []ModelPhase{"", "unknown"} {
			chatModel, err := router.Resolve(phase)

			if !errors.Is(err, ErrInvalidPhase) {
				t.Fatalf("want ErrInvalidPhase, got %v", err)
			}

			if chatModel != nil {
				t.Fatal("expected nil model")
			}
		}
	})
}

func TestPhaseModelRouterNilModel(t *testing.T) {
	t.Run("nil default model", func(t *testing.T) {
		router, err := NewPhaseModelRouter(nil, nil)

		if !errors.Is(err, ErrNilDefaultModel) {
			t.Fatalf("want ErrNilDefaultModel, got %v", err)
		}

		if router != nil {
			t.Fatal("expected nil router")
		}
	})

	t.Run("nil override model", func(t *testing.T) {
		router, err := NewPhaseModelRouter(
			&scriptedModel{},
			map[ModelPhase]model.ChatModel{
				PhasePlanning: nil,
			},
		)

		if !errors.Is(err, ErrNilPhaseModel) {
			t.Fatalf("want ErrNilPhaseModel, got %v", err)
		}

		if router != nil {
			t.Fatal("expected nil router")
		}
	})
}

func TestPhaseModelRouterClone(t *testing.T) {
	defaultModel := &scriptedModel{}
	strong := &scriptedModel{}
	replacement := &scriptedModel{}

	overrides := map[ModelPhase]model.ChatModel{
		PhasePlanning: strong,
	}

	router, err := NewPhaseModelRouter(defaultModel, overrides)
	if err != nil {
		t.Fatal(err)
	}

	overrides[PhasePlanning] = replacement
	overrides[PhaseTask] = replacement

	chatModel, err := router.Resolve(PhasePlanning)
	if err != nil {
		t.Fatal(err)
	}

	if chatModel != strong {
		t.Fatal("original override was modified")
	}

	delete(overrides, PhasePlanning)

	chatModel, err = router.Resolve(PhasePlanning)
	if err != nil {
		t.Fatal(err)
	}

	if chatModel != strong {
		t.Fatal("original override was deleted")
	}

	chatModel, err = router.Resolve(PhaseTask)
	if err != nil {
		t.Fatal(err)
	}

	if chatModel != defaultModel {
		t.Fatal("external override should not affect router")
	}
}

func newPhaseRoutingTestAgent(
	t *testing.T,
	defaultModel model.ChatModel,
	overrides map[ModelPhase]model.ChatModel,
	registry *tool.Registry,
	budget RunBudget,
) *Agent {
	t.Helper()

	base := newTestAgent(
		t,
		defaultModel,
		registry,
		budget,
		8192,
	)

	config := base.config
	config.PhaseModels = overrides

	agent, err := NewAgent(
		defaultModel,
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

func TestAgentPhaseRouting(t *testing.T) {
	strong := &scriptedModel{
		steps: []modelStep{
			{
				response: makeStopResponse(
					`{"steps":["Check port 8080"]}`,
				),
			},
			{
				response: makeStopResponse(
					`{"passed":true,"feedback":""}`,
				),
			},
		},
	}

	lightweight := &scriptedModel{
		steps: []modelStep{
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
		},
	}

	agent := newPhaseRoutingTestAgent(
		t,
		lightweight,
		map[ModelPhase]model.ChatModel{
			PhasePlanning: strong,
			PhaseVerify:   strong,
			PhaseReplan:   strong,
		},
		newPortRegistry(t, successfulPortHandler),
		RunBudget{
			MaxModelCalls: 10,
			MaxToolCalls:  5,
		},
	)

	result, err := agent.RunPlanned(
		context.Background(),
		"phase-routing-run",
		"Analyze service startup failure",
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

	if len(strong.requests) != 2 {
		t.Fatalf(
			"want 2 strong model calls, got %d",
			len(strong.requests),
		)
	}

	if len(lightweight.requests) != 3 {
		t.Fatalf(
			"want 3 lightweight model calls, got %d",
			len(lightweight.requests),
		)
	}

	if strong.requests[0].ResponseFormat == nil {
		t.Fatal("planning should use structured output")
	}

	if strong.requests[1].ResponseFormat == nil {
		t.Fatal("verification should use structured output")
	}

	if len(lightweight.requests[0].ToolInfo) == 0 {
		t.Fatal("task execution should expose tools")
	}

	expected := "The service cannot start because port 8080 is occupied"

	if result.Answer != expected {
		t.Fatalf("want %q, got %q", expected, result.Answer)
	}

	if len(result.Verifications) != 1 ||
		!result.Verifications[0].Passed {
		t.Fatal("expected successful verification")
	}

	var expectedTokens int64

	for _, step := range result.Steps {
		expectedTokens += step.Usage.TotalTokens()
	}

	if result.Usage.TotalTokens() != expectedTokens {
		t.Fatalf(
			"want %d tokens, got %d",
			expectedTokens,
			result.Usage.TotalTokens(),
		)
	}
}

func TestAgentPhaseRoutingReAct(t *testing.T) {
	defaultModel := &scriptedModel{}

	reactModel := &scriptedModel{
		steps: []modelStep{
			{
				response: makeStopResponse("ReAct model answer"),
			},
		},
	}

	agent := newPhaseRoutingTestAgent(
		t,
		defaultModel,
		map[ModelPhase]model.ChatModel{
			PhaseReAct: reactModel,
		},
		tool.NewRegistry(),
		RunBudget{
			MaxModelCalls: 5,
			MaxToolCalls:  5,
		},
	)

	result, err := agent.Run(
		context.Background(),
		"react-routing-run",
		"Hello",
	)
	if err != nil {
		t.Fatal(err)
	}

	assertRunResult(t, result, RunSucceeded, 1, 0, 1)

	if result.Answer != "ReAct model answer" {
		t.Fatalf("unexpected answer: %q", result.Answer)
	}

	if len(defaultModel.requests) != 0 {
		t.Fatal("default model should not be called")
	}

	if len(reactModel.requests) != 1 {
		t.Fatal("ReAct model should be called once")
	}
}

func TestAgentPhaseRoutingBudget(t *testing.T) {
	strong := &scriptedModel{
		steps: []modelStep{
			{
				response: makeStopResponse(
					`{"steps":["Check port 8080"]}`,
				),
			},
		},
	}

	lightweight := &scriptedModel{
		steps: []modelStep{
			{
				response: makeStopResponse("Task completed"),
			},
		},
	}

	agent := newPhaseRoutingTestAgent(
		t,
		lightweight,
		map[ModelPhase]model.ChatModel{
			PhasePlanning: strong,
		},
		tool.NewRegistry(),
		RunBudget{
			MaxModelCalls: 1,
			MaxToolCalls:  5,
		},
	)

	result, err := agent.RunPlanned(
		context.Background(),
		"budget-routing-run",
		"Check port 8080",
	)

	if err == nil {
		t.Fatal("expected budget exceeded error")
	}

	if result.Status != RunBudgetExceeded {
		t.Fatalf(
			"want RunBudgetExceeded, got %s",
			result.Status,
		)
	}

	if result.ModelCalls != 1 {
		t.Fatalf("want 1 model call, got %d", result.ModelCalls)
	}

	if len(strong.requests) != 1 {
		t.Fatal("planning model should be called once")
	}

	if len(lightweight.requests) != 0 {
		t.Fatal("task model should not bypass shared budget")
	}
}

func TestAgentDefaultModelCompatibility(t *testing.T) {
	defaultModel := &scriptedModel{
		steps: []modelStep{
			{
				response: makeStopResponse(
					`{"steps":["Analyze problem"]}`,
				),
			},
			{
				response: makeStopResponse("Task completed"),
			},
			{
				response: makeStopResponse("Final answer"),
			},
			{
				response: makeStopResponse(
					`{"passed":true,"feedback":""}`,
				),
			},
		},
	}

	agent := newTestAgent(
		t,
		defaultModel,
		tool.NewRegistry(),
		RunBudget{
			MaxModelCalls: 5,
			MaxToolCalls:  5,
		},
		8192,
	)

	result, err := agent.RunPlanned(
		context.Background(),
		"compatibility-run",
		"Analyze problem",
	)
	if err != nil {
		t.Fatal(err)
	}

	assertRunResult(
		t,
		result.RunResult,
		RunSucceeded,
		4,
		0,
		4,
	)

	if result.Answer != "Final answer" {
		t.Fatalf("unexpected answer: %q", result.Answer)
	}

	if len(defaultModel.requests) != 4 {
		t.Fatalf(
			"want 4 default model calls, got %d",
			len(defaultModel.requests),
		)
	}
}

type phaseRoutingStreamingModel struct {
	*scriptedModel
	streamCalls int
}

var _ model.StreamingChatModel = (*phaseRoutingStreamingModel)(nil)

func (m *phaseRoutingStreamingModel) Stream(
	ctx context.Context,
	request schema.GenerateRequest,
	onTextDelta func(string) error,
) (*schema.GenerateResponse, error) {
	m.streamCalls++

	response, err := m.Generate(ctx, request)
	if err != nil {
		return nil, err
	}

	if onTextDelta != nil && response.Message.Content != "" {
		if err := onTextDelta(response.Message.Content); err != nil {
			return nil, err
		}
	}

	return response, nil
}

func TestAgentPhaseRoutingStreaming(t *testing.T) {
	strong := &phaseRoutingStreamingModel{
		scriptedModel: &scriptedModel{
			steps: []modelStep{
				{
					response: makeStopResponse(
						`{"steps":["Analyze problem"]}`,
					),
				},
				{
					response: makeStopResponse(
						`{"passed":true,"feedback":""}`,
					),
				},
			},
		},
	}

	lightweight := &phaseRoutingStreamingModel{
		scriptedModel: &scriptedModel{
			steps: []modelStep{
				{
					response: makeStopResponse("Task completed"),
				},
				{
					response: makeStopResponse("Final answer"),
				},
			},
		},
	}

	agent := newPhaseRoutingTestAgent(
		t,
		lightweight,
		map[ModelPhase]model.ChatModel{
			PhasePlanning: strong,
			PhaseVerify:   strong,
		},
		tool.NewRegistry(),
		RunBudget{
			MaxModelCalls: 10,
			MaxToolCalls:  5,
		},
	)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		3*time.Second,
	)
	defer cancel()

	events, results := agent.RunPlannedStream(
		ctx,
		"stream-routing-run",
		"Analyze problem",
	)

	var textDeltas []AgentEvent

	for event := range events {
		if event.Type == EventTextDelta {
			textDeltas = append(textDeltas, event)
		}
	}

	outcome, ok := <-results
	if !ok {
		t.Fatal("expected stream result")
	}

	if outcome.Err != nil {
		t.Fatal(outcome.Err)
	}

	assertRunResult(
		t,
		outcome.Result.RunResult,
		RunSucceeded,
		4,
		0,
		4,
	)

	if strong.streamCalls != 0 {
		t.Fatal("planning and verification should not stream")
	}

	if lightweight.streamCalls != 1 {
		t.Fatalf(
			"want 1 stream call, got %d",
			lightweight.streamCalls,
		)
	}

	if len(strong.requests) != 2 {
		t.Fatal("expected 2 strong model requests")
	}

	if len(lightweight.requests) != 2 {
		t.Fatal("expected 2 lightweight model requests")
	}

	if len(textDeltas) != 1 {
		t.Fatalf(
			"want 1 text delta, got %d",
			len(textDeltas),
		)
	}

	if textDeltas[0].Phase != PhaseTask {
		t.Fatalf("unexpected phase: %s", textDeltas[0].Phase)
	}

	if textDeltas[0].ModelCall != 2 {
		t.Fatalf(
			"want model call 2, got %d",
			textDeltas[0].ModelCall,
		)
	}

	if textDeltas[0].Delta != "Task completed" {
		t.Fatalf("unexpected delta: %q", textDeltas[0].Delta)
	}

	if outcome.Result.Answer != "Final answer" {
		t.Fatalf(
			"unexpected answer: %q",
			outcome.Result.Answer,
		)
	}
}

func TestAgentPhaseRoutingStreamingFallback(t *testing.T) {
	defaultModel := &phaseRoutingStreamingModel{
		scriptedModel: &scriptedModel{},
	}

	reactModel := &scriptedModel{
		steps: []modelStep{
			{
				response: makeStopResponse("Synchronous answer"),
			},
		},
	}

	agent := newPhaseRoutingTestAgent(
		t,
		defaultModel,
		map[ModelPhase]model.ChatModel{
			PhaseReAct: reactModel,
		},
		tool.NewRegistry(),
		RunBudget{
			MaxModelCalls: 5,
			MaxToolCalls:  5,
		},
	)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		3*time.Second,
	)
	defer cancel()

	events, results := agent.RunStream(
		ctx,
		"stream-fallback-run",
		"Hello",
	)

	textDeltaCount := 0

	for event := range events {
		if event.Type == EventTextDelta {
			textDeltaCount++
		}
	}

	outcome, ok := <-results
	if !ok {
		t.Fatal("expected stream result")
	}

	if outcome.Err != nil {
		t.Fatal(outcome.Err)
	}

	assertRunResult(
		t,
		outcome.Result,
		RunSucceeded,
		1,
		0,
		1,
	)

	if outcome.Result.Answer != "Synchronous answer" {
		t.Fatalf(
			"unexpected answer: %q",
			outcome.Result.Answer,
		)
	}

	if defaultModel.streamCalls != 0 ||
		len(defaultModel.requests) != 0 {
		t.Fatal("default model should not be called")
	}

	if len(reactModel.requests) != 1 {
		t.Fatal("selected model should be called once")
	}

	if textDeltaCount != 0 {
		t.Fatal("non-streaming model should not produce text deltas")
	}
}
