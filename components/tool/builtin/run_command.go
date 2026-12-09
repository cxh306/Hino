package builtin

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"

	"hino/components/structured"
	"hino/components/tool"
	"hino/schema"
)

type RunCommandInput struct {
	Command string `json:"command" jsonschema:"required,minLength=1,maxLength=64"`
}

// NewRunCommandTool is opt-in. The workspace must be trusted to execute code.
func NewRunCommandTool(registry *structured.SchemaRegistry, workspace *Workspace) (tool.Tool, error) {
	if workspace == nil || workspace.root == "" {
		return nil, ErrInvalidWorkspace
	}
	goPath, err := exec.LookPath("go")
	if err != nil {
		return nil, fmt.Errorf("locate trusted Go executable: %w", err)
	}
	if !filepath.IsAbs(goPath) {
		return nil, fmt.Errorf("Go executable must be on an absolute operator PATH")
	}
	env := goTestEnv()
	return tool.NewGenericTool(registry, tool.Config{
		Name:         "run_command",
		Description:  "Run only the exact command go test ./... in the trusted workspace (CGO disabled, cached dependencies only, no shell or custom flags). Runs project code; respect authorization. Returns passed, exit_code and bounded output. A nonzero exit code is an observed test/build failure, not a transport error. Do not claim tests passed unless passed is true.",
		ParallelSafe: false,
		Capability:   schema.CapabilityExecute,
		RetainResult: true,
	}, func(ctx context.Context, input RunCommandInput) (RunCommandOutput, error) {
		args, err := goTestArgs(input.Command)
		if err != nil {
			return RunCommandOutput{}, fmt.Errorf("%w: %w", tool.ErrToolNotApplied, err)
		}
		// Serialize against writes via the same Workspace instance. This is not
		// protection against other processes or a sandbox for the test code.
		workspace.writeMu.Lock()
		defer workspace.writeMu.Unlock()
		ctx, cancel := context.WithTimeout(ctx, commandRunTimeout)
		defer cancel()
		result, err := runCommandProcess(ctx, workspace.root, goPath, args, env)
		if errors.Is(err, ErrCommandNotStarted) {
			return result, fmt.Errorf("%w: %w", tool.ErrToolNotApplied, err)
		}
		return result, err
	})
}
