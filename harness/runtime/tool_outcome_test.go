package runtime

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"hino/components/tool"
	"hino/schema"
)

type outcomeTestTool struct {
	capability schema.ToolCapability
	failure    error
	calls      int
}

func (t *outcomeTestTool) Info() schema.ToolInfo {
	return schema.ToolInfo{Name: "change", Description: "test operation", Parameters: []byte(`{"type":"object"}`), Capability: t.capability}
}
func (t *outcomeTestTool) Execute(context.Context, string) (string, error) {
	t.calls++
	return "", t.failure
}

func TestRunToolOutcomeUnknown(t *testing.T) {
	for _, tc := range []struct {
		name       string
		capability schema.ToolCapability
		failure    error
		stop       bool
	}{
		{"write", schema.CapabilityWrite, errors.New("response lost"), true},
		{"unclassified", "", errors.New("response lost"), true},
		{"read", schema.CapabilityRead, errors.New("response lost"), false},
		{"invalid arguments", schema.CapabilityWrite, tool.ErrInvalidArguments, false},
		{"confirmed not applied", schema.CapabilityWrite, errors.Join(tool.ErrToolExecution, tool.ErrToolNotApplied), false},
		{"cancellation is uncertain", schema.CapabilityWrite, errors.Join(tool.ErrToolNotApplied, context.Canceled), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			registry := tool.NewRegistry()
			operation := &outcomeTestTool{capability: tc.capability, failure: tc.failure}
			if err := registry.Register(operation); err != nil {
				t.Fatal(err)
			}
			call := schema.ToolCall{ID: "c1", Name: "change", Arguments: `{}`}
			m := &scriptedModel{steps: []modelStep{{response: makeToolResponse(call)}, {response: makeStopResponse("answer")}}}
			a := newTestAgent(t, m, registry, RunBudget{MaxModelCalls: 2, MaxToolCalls: 1}, 8192)
			r, err := a.Run(context.Background(), "run", "perform operation")
			if operation.calls != 1 {
				t.Fatal(operation.calls)
			}
			if tc.stop {
				if !errors.Is(err, ErrToolOutcomeUnknown) {
					t.Fatalf("err=%v", err)
				}
				assertRunResult(t, r, RunFailed, 1, 1, 1)
			} else {
				if err != nil {
					t.Fatal(err)
				}
				assertRunResult(t, r, RunSucceeded, 2, 1, 2)
			}
			if len(r.Steps[0].ToolResults) != 1 || r.Steps[0].ToolResults[0].OutcomeUnknown != tc.stop {
				t.Fatal(r.Steps)
			}
		})
	}
}

func TestCheckpointUnknownToolOutcome(t *testing.T) {
	ctx := context.Background()
	f, err := OpenCheckpointFile(filepath.Join(t.TempDir(), "run.json"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	registry := tool.NewRegistry()
	operation := &outcomeTestTool{capability: schema.CapabilityWrite, failure: errors.New("response lost")}
	if err := registry.Register(operation); err != nil {
		t.Fatal(err)
	}
	m := &scriptedModel{steps: []modelStep{{response: makeToolResponse(schema.ToolCall{ID: "c1", Name: "change", Arguments: `{}`})}}}
	a := newTestAgent(t, m, registry, RunBudget{MaxModelCalls: 2, MaxToolCalls: 1}, 8192)
	r, err := a.RunCheckpoint(ctx, f, "run", "change state", 1)
	if !errors.Is(err, ErrToolOutcomeUnknown) || r.Status != RunFailed {
		t.Fatalf("run=%+v err=%v", r, err)
	}
	if _, err := a.ResumeCheckpoint(ctx, f, 0); !errors.Is(err, ErrCheckpointUncertain) {
		t.Fatalf("resume=%v", err)
	}
	if operation.calls != 1 || len(m.requests) != 1 {
		t.Fatal("unexpected replay")
	}
}
