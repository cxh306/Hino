package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"hino/applications/coding"
	ceval "hino/applications/coding/evaluation"
	"hino/components/model/openai"
	"hino/components/tool"
	"hino/harness/runtime"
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
		o.RuntimeErrorCode = codingRuntimeErrorCode(err)
		for _, step := range r.Run.Steps {
			o.FinishReason = step.FinishReason
			o.Batches = append(o.Batches, []schema.ToolResult(step.ToolResults))
		}
		// Verification is graded separately from Runtime status below.
		return o, err
	})
	enc := json.NewEncoder(stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(struct {
		Suite           string `json:"suite"`
		Provider        string `json:"provider"`
		Model           string `json:"model"`
		ReasoningEffort string `json:"reasoning_effort,omitempty"`
		Mode            string `json:"mode"`
		Parallel        int    `json:"parallel"`
		ContextWindow   int    `json:"context_window"`
		MaxOutputTokens int    `json:"max_output_tokens"`
		MaxModelCalls   int    `json:"max_model_calls"`
		MaxToolCalls    int    `json:"max_tool_calls"`
		Timeout         string `json:"timeout_per_case"`
		ceval.Report
	}{"coding", c.Provider, c.Model, c.ReasoningEffort, c.Mode, parallel, c.ContextWindow, c.MaxOutputTokens, c.MaxModelCalls, c.MaxToolCalls, c.Timeout.String(), report}); err != nil {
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

// Do not copy raw provider errors, tool arguments, or model text to reports.
func codingRuntimeErrorCode(err error) string {
	var api *openai.APIError
	switch {
	case err == nil:
		return ""
	case errors.Is(err, runtime.ErrModelOutputTruncated):
		return "model_output_truncated"
	case errors.Is(err, runtime.ErrModelRefused):
		return "model_refused"
	case errors.Is(err, runtime.ErrInvalidModelResponse):
		return "invalid_model_response"
	case errors.Is(err, runtime.ErrToolOutcomeUnknown):
		return "tool_outcome_unknown"
	case errors.Is(err, runtime.ErrModelBudgetExceeded):
		return "model_budget_exceeded"
	case errors.Is(err, runtime.ErrToolBudgetExceeded):
		return "tool_budget_exceeded"
	case errors.Is(err, context.DeadlineExceeded):
		return "deadline_exceeded"
	case errors.Is(err, context.Canceled):
		return "canceled"
	case errors.As(err, &api):
		return fmt.Sprintf("provider_http_%d", api.StatusCode)
	default:
		return "execution_error"
	}
}
