package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"hino/components/tool"
	"hino/harness/evaluation"
	"hino/harness/runtime"
)

// Evaluation intentionally exposes only model/mode and run limits. It uses
// private, synthetic fixtures and no memory, MCP, skills, or artifact store.
func runEval(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	var c Config
	var repeat, parallel int
	var suite string
	var enableGoTest bool
	fs := flag.NewFlagSet("eval", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&c.ReasoningEffort, "reasoning-effort", "", "Ollama only: none to request disabled thinking")
	fs.StringVar(&suite, "suite", "diagnostic", "diagnostic or coding")
	fs.IntVar(&parallel, "parallel", 1, "coding trials in parallel (1-4)")
	fs.BoolVar(&enableGoTest, "enable-go-test", false, "explicitly allow non-sandboxed Go tests in synthetic coding fixtures")
	fs.StringVar(&c.Provider, "provider", ProviderOllama, "model provider")
	fs.StringVar(&c.Model, "model", os.Getenv("AETHER_MODEL"), "model name")
	fs.StringVar(&c.BaseURL, "base-url", "", "model API base URL")
	fs.StringVar(&c.Mode, "mode", ModeReAct, "react, planned or dag")
	fs.IntVar(&repeat, "repeat", 1, "trials per case (1-20)")
	fs.IntVar(&c.ContextWindow, "context-window", 16384, "context window")
	fs.IntVar(&c.MaxOutputTokens, "max-output-tokens", 2048, "output token budget")
	fs.IntVar(&c.MaxModelCalls, "max-model-calls", 20, "model calls per case")
	fs.IntVar(&c.MaxToolCalls, "max-tool-calls", 20, "tool calls per case")
	fs.DurationVar(&c.Timeout, "timeout", 5*time.Minute, "timeout per case")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if fs.NArg() != 0 || repeat < 1 || repeat > 20 {
		return errors.New("eval takes no prompt; repeat must be 1-20")
	}
	c.APIKey = os.Getenv("OPENAI_API_KEY")
	c.PermissionMode = tool.ModeReadOnly
	c.Prompt = "evaluation" // Config.Validate requires a prompt; each case supplies its own goal.
	if err := c.Validate(); err != nil {
		return err
	}
	switch suite {
	case "coding":
		if c.Mode != ModeReAct || !enableGoTest || parallel < 1 || parallel > 4 {
			return errors.New("coding evaluation requires react, --enable-go-test and parallel 1-4")
		}
		return runCodingEval(ctx, c, repeat, parallel, stdout)
	case "diagnostic":
		if parallel != 1 || enableGoTest {
			return errors.New("parallel and Go test execution are coding evaluation options")
		}
	default:
		return fmt.Errorf("unknown evaluation suite: %s", suite)
	}
	root, err := os.MkdirTemp("", "hino-eval-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(root)
	c.ConfigRoot = root
	c.LogRoot = root
	if err := os.WriteFile(filepath.Join(root, evaluation.ConfigName), []byte(evaluation.ConfigContent), 0600); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(root, evaluation.LogName), []byte(evaluation.LogContent), 0600); err != nil {
		return err
	}
	agent, err := buildAgent(ctx, c, nil)
	if err != nil {
		return err
	}
	report, runErr := evaluation.Run(ctx, evaluation.Cases(), repeat, func(ctx context.Context, id, goal string) (runtime.RunResult, error) {
		caseCtx, cancel := context.WithTimeout(ctx, c.Timeout)
		defer cancel()
		switch c.Mode {
		case ModePlanned:
			r, err := agent.RunPlanned(caseCtx, id, goal)
			return r.RunResult, err
		case ModeDAG:
			r, err := agent.RunDAG(caseCtx, id, goal)
			return r.RunResult, err
		default:
			return agent.Run(caseCtx, id, goal)
		}
	})
	enc := json.NewEncoder(stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(struct {
		Provider        string `json:"provider"`
		Model           string `json:"model"`
		Mode            string `json:"mode"`
		ContextWindow   int    `json:"context_window"`
		MaxOutputTokens int    `json:"max_output_tokens"`
		MaxModelCalls   int    `json:"max_model_calls"`
		MaxToolCalls    int    `json:"max_tool_calls"`
		Timeout         string `json:"timeout_per_case"`
		evaluation.Report
	}{c.Provider, c.Model, c.Mode, c.ContextWindow, c.MaxOutputTokens, c.MaxModelCalls, c.MaxToolCalls, c.Timeout.String(), report}); err != nil {
		return errors.Join(runErr, err)
	}
	if runErr != nil {
		return runErr
	}
	if report.Passed != report.Planned {
		return fmt.Errorf("evaluation failed: %d/%d passed", report.Passed, report.Planned)
	}
	return nil
}
