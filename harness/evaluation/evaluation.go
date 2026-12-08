// Package evaluation runs small, deterministic task-level checks outside the Agent.
package evaluation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"hino/harness/runtime"
	"hino/schema"
)

// The fixtures are synthetic and independent of the machine's live port state.
const (
	ConfigName    = "eval-service.json"
	ConfigContent = `{"host":"127.0.0.1","port":19473}`
	LogName       = "eval-service.log"
	LogContent    = "[INFO] startup\n[ERROR] EVAL_BIND_42\n"
)

// Case has a narrow, objectively gradable answer contract and required evidence.
// The expected value is never included in the model prompt.
type Case struct {
	Name       string
	Goal       string
	Expected   string
	NeedConfig bool
	NeedLog    bool
}

func Cases() []Case {
	return []Case{
		{Name: "configured-port", Goal: "Read eval-service.json. Report only the configured port as decimal digits. Do not check a live listener.", Expected: "19473", NeedConfig: true},
		{Name: "startup-error", Goal: "Read eval-service.log. Report only the exact error code on the ERROR line, without the log level or explanation.", Expected: "EVAL_BIND_42", NeedLog: true},
		{Name: "config-and-log", Goal: "Read eval-service.json and eval-service.log. Report the configured port followed by | and the exact error code on the ERROR line. No spaces or explanation. Do not check a live listener.", Expected: "19473|EVAL_BIND_42", NeedConfig: true, NeedLog: true},
	}
}

type Outcome struct {
	Case       string             `json:"case"`
	Trial      int                `json:"trial"`
	Passed     bool               `json:"passed"`
	Status     runtime.RunStatus  `json:"runtime_status"`
	Reasons    []string           `json:"reasons,omitempty"`
	ModelCalls int                `json:"model_calls"`
	ToolCalls  int                `json:"tool_calls"`
	Usage      schema.TokenUsage  `json:"usage"`
	Duration   time.Duration      `json:"duration_ns"`
	Metrics    runtime.RunMetrics `json:"metrics"`
}

// Grade never invokes a model and never mutates a RunResult. Matching a final
// answer alone is insufficient: the corresponding successful evidence must exist.
func Grade(c Case, result runtime.RunResult, runErr error) Outcome {
	o := Outcome{Case: c.Name, Status: result.Status, ModelCalls: result.ModelCalls, ToolCalls: result.ToolCalls, Usage: result.Usage, Metrics: result.Metrics()}
	if runErr != nil || result.Status != runtime.RunSucceeded || result.Error != "" {
		o.Reasons = append(o.Reasons, "runtime did not complete successfully")
	}
	if strings.TrimSpace(result.Answer) != c.Expected {
		o.Reasons = append(o.Reasons, "final answer mismatch")
	}
	if c.NeedConfig && !hasEvidence(result.Steps, "read_config", ConfigName, configMatches) {
		o.Reasons = append(o.Reasons, "missing successful configuration evidence")
	}
	if c.NeedLog && !hasEvidence(result.Steps, "read_log", LogName, logMatches) {
		o.Reasons = append(o.Reasons, "missing successful log evidence")
	}
	o.Passed = len(o.Reasons) == 0
	return o
}

// Match calls and results within the same step. Never infer success from the
// presence of a tool name alone or from a model-generated verification answer.
func hasEvidence(steps []runtime.StepRecord, name, path string, match func(string) bool) bool {
	for _, step := range steps {
		for _, call := range step.Message.ToolCalls {
			if call.Name != name || call.ID == "" {
				continue
			}
			var args struct {
				Path string `json:"path"`
			}
			if json.Unmarshal([]byte(call.Arguments), &args) != nil || args.Path != path {
				continue
			}
			for _, result := range step.ToolResults {
				if result.CallID != call.ID || result.Name != name || result.IsError || result.ArtifactID != "" {
					continue
				}
				var out struct {
					Path    string `json:"path"`
					Content string `json:"content"`
				}
				if json.Unmarshal([]byte(result.Content), &out) == nil && out.Path == path && match(out.Content) {
					return true
				}
			}
		}
	}
	return false
}

func configMatches(content string) bool {
	var cfg struct {
		Port int `json:"port"`
	}
	return json.Unmarshal([]byte(content), &cfg) == nil && cfg.Port == 19473
}
func logMatches(content string) bool {
	for _, line := range strings.Split(content, "\n") {
		if strings.TrimSuffix(line, "\r") == "[ERROR] EVAL_BIND_42" {
			return true
		}
	}
	return false
}

type Runner func(ctx context.Context, runID, goal string) (runtime.RunResult, error)

type Report struct {
	Planned     int       `json:"planned"`
	Executed    int       `json:"executed"`
	Passed      int       `json:"passed"`
	SuccessRate float64   `json:"success_rate"` // fraction of executed trials, not planned trials
	Outcomes    []Outcome `json:"outcomes"`
}

// Run evaluates cases sequentially, with a fresh run ID for every trial.
// A failed case is recorded and does not stop the suite; parent cancellation does.
func Run(ctx context.Context, cases []Case, repeat int, run Runner) (Report, error) {
	if len(cases) == 0 || repeat < 1 || repeat > 20 || run == nil {
		return Report{}, errors.New("invalid evaluation configuration")
	}
	r := Report{Planned: len(cases) * repeat, Outcomes: make([]Outcome, 0, len(cases)*repeat)}
	for trial := 1; trial <= repeat; trial++ {
		for i, c := range cases {
			if err := ctx.Err(); err != nil {
				return r, err
			}
			started := time.Now()
			result, err := run(ctx, fmt.Sprintf("eval-%d-%d", trial, i+1), c.Goal)
			outcome := Grade(c, result, err)
			outcome.Trial = trial
			outcome.Duration = time.Since(started)
			r.Outcomes = append(r.Outcomes, outcome)
			r.Executed++
			if outcome.Passed {
				r.Passed++
			}
			r.SuccessRate = float64(r.Passed) / float64(r.Executed)
			if err := ctx.Err(); err != nil {
				return r, err
			}
		}
	}
	return r, nil
}
