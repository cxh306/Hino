package coding

import (
	"context"
	"errors"
	"strings"
	"testing"

	"hino/components/model"
	"hino/components/structured"
	"hino/components/tool"
	"hino/harness/contextmgr"
	"hino/harness/runtime"
	"hino/harness/token"
	"hino/schema"
)

func stop(text string) model.MockStep {
	return model.MockStep{Response: &schema.GenerateResponse{Message: schema.AssistantMessage(text), FinishReason: schema.FinishStop}}
}
func call(name, id, args string) model.MockStep {
	return model.MockStep{Response: &schema.GenerateResponse{Message: schema.Message{Role: schema.RoleAssistant, ToolCalls: []schema.ToolCall{{Name: name, ID: id, Arguments: args}}}, FinishReason: schema.FinishToolCalls}}
}

// A trusted mock command returns deterministic evidence, not a real process.
// Existing Commit 67 covers actual Go command execution.
func newTestService(t *testing.T, required bool, steps ...model.MockStep) (*Service, *model.MockModel) {
	t.Helper()
	m := model.NewMockModel(steps...)
	schemas := structured.NewSchemaRegistry()
	reg := tool.NewRegistry()
	runner, err := tool.NewGenericTool(schemas, tool.Config{Name: "run_command", Description: "test stub", Capability: schema.CapabilityExecute}, func(_ context.Context, in struct {
		Command string `json:"command" jsonschema:"required"`
	}) (struct {
		Passed   bool `json:"passed"`
		ExitCode int  `json:"exit_code"`
	}, error) { out := struct {
		Passed   bool `json:"passed"`
		ExitCode int  `json:"exit_code"`
	}{true, 0}; if in.Command != "go test ./..." {
		return out, errors.New("unexpected command")
	}; return out, nil })
	if err != nil {
		t.Fatal(err)
	}
	if err = reg.Register(runner); err != nil {
		t.Fatal(err)
	}
	manager, err := contextmgr.NewManager(token.NewEstimator(), contextmgr.Budget{ContextWindow: 8192, ReservedOutput: 1024, SafetyMargin: 256})
	if err != nil {
		t.Fatal(err)
	}
	policy, err := tool.NewModePolicy(tool.ModeAuto)
	if err != nil {
		t.Fatal(err)
	}
	agent, err := runtime.NewAgent(m, reg, tool.ExecutorConfig{Permission: policy}, manager, schemas, runtime.AgentConfig{Budget: runtime.RunBudget{MaxModelCalls: 5, MaxToolCalls: 5}})
	if err != nil {
		t.Fatal(err)
	}
	service, err := NewService(agent, required)
	if err != nil {
		t.Fatal(err)
	}
	return service, m
}

func TestServicePlainAndStream(t *testing.T) {
	for _, stream := range []bool{false, true} {
		s, m := newTestService(t, true, call("run_command", "c1", `{"command":"go test ./..."}`), stop("verified"))
		req := Request{RunID: "run", Goal: "test"}
		events := 0
		if stream {
			req.OnEvent = func(runtime.AgentEvent) error { events++; return nil }
		}
		result, err := s.Run(context.Background(), req)
		if err != nil || result.Run.Status != runtime.RunSucceeded || result.Evidence.TestStatus != TestPassed || result.VerificationError() != nil || result.TaskOutcome != TaskUnknown {
			t.Fatalf("stream=%v result=%+v err=%v", stream, result, err)
		}
		if stream != (events > 0) || m.CallCount() != 2 || !strings.Contains(m.Requests()[0].History[len(m.Requests()[0].History)-1].Content, "Explicit completion requirement") {
			t.Fatalf("stream=%v events=%d calls=%d", stream, events, m.CallCount())
		}
	}
}

func TestServiceDoesNotTrustModelClaim(t *testing.T) {
	s, _ := newTestService(t, true, stop("tests passed"))
	r, err := s.Run(context.Background(), Request{RunID: "run", Goal: "test"})
	if err != nil || r.Run.Status != runtime.RunSucceeded || r.TaskOutcome != TaskNotAchieved || !errors.Is(r.VerificationError(), ErrVerificationRequired) {
		t.Fatalf("%+v %v", r, err)
	}
}

func TestServicePreservesFailure(t *testing.T) {
	boom := errors.New("model failed")
	s, _ := newTestService(t, true, call("run_command", "c1", `{"command":"go test ./..."}`), model.MockStep{Err: boom})
	r, err := s.Run(context.Background(), Request{RunID: "run", Goal: "test"})
	if !errors.Is(err, boom) || r.Run.Status != runtime.RunFailed || r.Evidence.TestStatus != TestPassed || r.TaskOutcome != TaskUnknown {
		t.Fatalf("%+v %v", r, err)
	}
}

func TestServiceStreamSinkFailure(t *testing.T) {
	s, _ := newTestService(t, false, stop("answer"))
	sinkErr := errors.New("closed sink")
	_, err := s.Run(context.Background(), Request{RunID: "run", Goal: "test", OnEvent: func(runtime.AgentEvent) error { return sinkErr }})
	if !errors.Is(err, sinkErr) {
		t.Fatal(err)
	}
}
