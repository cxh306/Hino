package builtin

import (
	"context"
	"errors"
	"os/exec"
	"testing"

	"hino/components/structured"
	"hino/components/tool"
	"hino/schema"
)

func TestRunCommandToolPolicy(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("Go unavailable")
	}
	w, err := NewWorkspace(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	runner, err := NewRunCommandTool(structured.NewSchemaRegistry(), w)
	if err != nil {
		t.Fatal(err)
	}
	if runner.Info().Capability != schema.CapabilityExecute || runner.Info().ParallelSafe {
		t.Fatal(runner.Info())
	}
	if _, err := runner.Execute(context.Background(), `{"command":"go test ./...; echo unsafe"}`); !errors.Is(err, tool.ErrToolNotApplied) || !errors.Is(err, ErrUnsupportedCommand) {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		mode             tool.PermissionMode
		approve, allowed bool
	}{
		{tool.ModeReadOnly, false, false}, {tool.ModeApproval, false, false}, {tool.ModeApproval, true, true}, {tool.ModeAuto, false, true},
	} {
		t.Run(string(tc.mode)+map[bool]string{true: "-approved", false: ""}[tc.approve], func(t *testing.T) {
			registry := tool.NewRegistry()
			if err := registry.Register(runner); err != nil {
				t.Fatal(err)
			}
			policy, err := tool.NewModePolicy(tc.mode)
			if err != nil {
				t.Fatal(err)
			}
			approvals := 0
			executor, err := tool.NewExecutor(registry, tool.ExecutorConfig{Permission: policy, Approve: func(_ context.Context, _ schema.ToolInfo, _ schema.ToolCall) (bool, error) {
				approvals++
				return tc.approve, nil
			}})
			if err != nil {
				t.Fatal(err)
			}
			results, err := executor.Execute(context.Background(), []schema.ToolCall{{ID: "cmd", Name: "run_command", Arguments: `{"command":"go test ./...; echo unsafe"}`}})
			if err != nil || len(results) != 1 || !results[0].IsError || results[0].OutcomeUnknown {
				t.Fatalf("%+v %v", results, err)
			}
			want := tool.ErrPermissionDenied.Error()
			if tc.allowed {
				want = ErrUnsupportedCommand.Error()
			}
			if results[0].Content != want {
				t.Fatalf("%q want %q", results[0].Content, want)
			}
			wantApprovals := 0
			if tc.mode == tool.ModeApproval {
				wantApprovals = 1
			}
			if approvals != wantApprovals {
				t.Fatal(approvals)
			}
		})
	}
}
