package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"hino/applications/coding"
	ceval "hino/applications/coding/evaluation"
	"hino/components/tool"
	"hino/schema"
)

func runCodingEval(ctx context.Context, c Config, repeat, parallel int, stdout io.Writer) error {
	report, runErr := ceval.Run(ctx, ceval.Options{Repeat: repeat, Parallel: parallel, Timeout: c.Timeout}, func(ctx context.Context, req ceval.Request) (ceval.Observation, error) {
		// Each trial creates a fresh model adapter, registry, workspace, and
		// Agent. No mutable agent, session, approval state or files are shared.
		cfg := c
		cfg.WorkspaceRoot = req.Root
		cfg.Prompt = req.Goal
		cfg.PermissionMode = tool.ModeAuto
		if req.ReadOnly {
			cfg.PermissionMode = tool.ModeReadOnly
		}
		cfg.EnableGoTest = req.RequireGoTest
		cfg.RequireGoTest = req.RequireGoTest
		if err := cfg.Validate(); err != nil {
			return ceval.Observation{}, err
		}
		agent, err := buildAgent(ctx, cfg, nil)
		if err != nil {
			return ceval.Observation{}, err
		}
		service, err := coding.NewService(agent, req.RequireGoTest)
		if err != nil {
			return ceval.Observation{}, err
		}
		r, err := service.Run(ctx, coding.Request{RunID: req.ID, Goal: req.Goal})
		o := ceval.Observation{Status: string(r.Run.Status), Answer: r.Run.Answer, TestStatus: string(r.Evidence.TestStatus), ModelCalls: r.Run.ModelCalls, ToolCalls: r.Run.ToolCalls, Usage: r.Run.Usage}
		for _, step := range r.Run.Steps {
			o.Batches = append(o.Batches, []schema.ToolResult(step.ToolResults))
		}
		return o, errors.Join(err, r.VerificationError())
	})
	enc := json.NewEncoder(stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(struct {
		Suite           string `json:"suite"`
		Provider        string `json:"provider"`
		Model           string `json:"model"`
		Mode            string `json:"mode"`
		Parallel        int    `json:"parallel"`
		ContextWindow   int    `json:"context_window"`
		MaxOutputTokens int    `json:"max_output_tokens"`
		MaxModelCalls   int    `json:"max_model_calls"`
		MaxToolCalls    int    `json:"max_tool_calls"`
		Timeout         string `json:"timeout_per_case"`
		ceval.Report
	}{"coding", c.Provider, c.Model, c.Mode, parallel, c.ContextWindow, c.MaxOutputTokens, c.MaxModelCalls, c.MaxToolCalls, c.Timeout.String(), report}); err != nil {
		return errors.Join(runErr, err)
	}
	if runErr != nil {
		return runErr
	}
	if report.Passed != report.Planned {
		return fmt.Errorf("coding evaluation failed: %d/%d passed", report.Passed, report.Planned)
	}
	return nil
}
