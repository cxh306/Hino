package evaluation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"hino/framework/compose"
	"hino/framework/runnable"
	"hino/schema"
)

// Request contains only inputs the runner is allowed to see, not expected output.
type Request struct {
	ID, Goal, Root          string
	ReadOnly, RequireGoTest bool
}

// Observation adapts the real Coding Service result without exposing its answer
// or raw tool contents in the final JSON report.
type Observation struct {
	Status, Answer, TestStatus string
	ModelCalls, ToolCalls      int
	Usage                      schema.TokenUsage
	Batches                    [][]schema.ToolResult
	RuntimeErrorCode           string
	FinishReason               schema.FinishReason
}
type Runner func(context.Context, Request) (Observation, error)

type Options struct {
	Repeat, Parallel int
	Timeout          time.Duration
}

// Trace contains only allowlisted names and execution flags, never raw inputs or results.
type ToolTrace struct {
	Batch          int    `json:"batch"`
	Name           string `json:"name"`
	IsError        bool   `json:"is_error"`
	OutcomeUnknown bool   `json:"outcome_unknown"`
}
type Grade struct {
	RuntimePassed    bool `json:"runtime_passed"`
	ObjectiveChecked bool `json:"objective_checked"`
	ObjectiveMet     bool `json:"objective_met"`
	ProcessRequired  bool `json:"process_required"`
	ProcessPassed    bool `json:"process_passed"`
	FixtureChecked   bool `json:"fixture_checked"`
	FixtureMatches   bool `json:"fixture_matches"`
}
type Outcome struct {
	Grade            Grade               `json:"grade"`
	RuntimeErrorCode string              `json:"runtime_error_code,omitempty"`
	FinishReason     schema.FinishReason `json:"finish_reason,omitempty"`
	ToolTrace        []ToolTrace         `json:"tool_trace"`
	Case             string              `json:"case"`
	Trial            int                 `json:"trial"`
	Passed           bool                `json:"passed"`
	Status           string              `json:"runtime_status"`
	TestStatus       string              `json:"test_status,omitempty"`
	Reasons          []string            `json:"reasons,omitempty"`
	ModelCalls       int                 `json:"model_calls"`
	ToolCalls        int                 `json:"tool_calls"`
	Usage            schema.TokenUsage   `json:"usage"`
	Duration         time.Duration       `json:"duration_ns"`
}
type Report struct {
	Planned     int               `json:"planned"`
	Executed    int               `json:"executed"`
	Passed      int               `json:"passed"`
	SuccessRate float64           `json:"success_rate"`
	Usage       schema.TokenUsage `json:"usage"`
	ModelCalls  int               `json:"model_calls"`
	ToolCalls   int               `json:"tool_calls"`
	WallTime    time.Duration     `json:"wall_time_ns"`
	Outcomes    []Outcome         `json:"outcomes"`
}

type trial struct {
	c testCase
	n int
}
type trialRun struct {
	trial trial
	root  string
	obs   Observation
	err   error
}

// Run batches Parallel components to bound concurrency; each trial has its own
// workspace, timeout and runner instance (the caller constructs the latter).
// A failed trial is data, not a Parallel failure; parent cancellation stops new work.
func Run(ctx context.Context, opt Options, run Runner) (r Report, err error) {
	if opt.Repeat < 1 || opt.Repeat > 20 || opt.Parallel < 1 || opt.Parallel > 4 || opt.Timeout <= 0 || run == nil {
		return r, errors.New("invalid coding evaluation configuration")
	}
	start := time.Now()
	defer func() { r.WallTime = time.Since(start) }()
	var jobs []trial
	for i := 1; i <= opt.Repeat; i++ {
		for _, c := range cases() {
			jobs = append(jobs, trial{c, i})
		}
	}
	r.Planned = len(jobs)
	r.Outcomes = make([]Outcome, 0, r.Planned)
	for offset := 0; offset < len(jobs); offset += opt.Parallel {
		if err := ctx.Err(); err != nil {
			return r, err
		}
		end := min(offset+opt.Parallel, len(jobs))
		branches := make([]runnable.Runnable[context.Context, *Outcome], 0, end-offset)
		for _, job := range jobs[offset:end] {
			branches = append(branches, runnable.RunnableFunc[context.Context, *Outcome](func(_ context.Context, parent context.Context) (*Outcome, error) {
				if parent.Err() != nil {
					return nil, nil
				}
				o := runTrial(parent, job, opt.Timeout, run)
				return &o, nil
			}))
		}
		// The actual parent context is passed as input. Keep the join alive to
		// collect started trial reports after parent cancellation; each runner
		// must cooperate with the real context and terminate its own work.
		outcomes, err := compose.Parallel(branches...).Invoke(context.WithoutCancel(ctx), ctx)
		if err != nil {
			return r, err
		}
		for _, o := range outcomes {
			if o == nil {
				continue
			}
			r.Outcomes = append(r.Outcomes, *o)
			r.Executed++
			if o.Passed {
				r.Passed++
			}
			r.Usage.Add(o.Usage)
			r.ModelCalls += o.ModelCalls
			r.ToolCalls += o.ToolCalls
		}
		if r.Executed > 0 {
			r.SuccessRate = float64(r.Passed) / float64(r.Executed)
		}
		if err := ctx.Err(); err != nil {
			return r, err
		}
	}
	return r, nil
}

func runTrial(parent context.Context, job trial, timeout time.Duration, run Runner) (out Outcome) {
	started := time.Now()
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	root, err := os.MkdirTemp("", "hino-coding-eval-*")
	if err != nil {
		return Outcome{Case: job.c.name, Trial: job.n, Reasons: []string{"workspace setup failed"}, Duration: time.Since(started)}
	}
	defer func() {
		if os.RemoveAll(root) != nil {
			out.Reasons = append(out.Reasons, "workspace cleanup failed")
			out.Passed = false
		}
		out.Duration = time.Since(started)
	}()
	prepareAndExecute := runnable.RunnableFunc[trial, trialRun](func(ctx context.Context, j trial) (trialRun, error) {
		x := trialRun{trial: j, root: root}
		for name, content := range j.c.initial {
			if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0600); err != nil {
				x.err = err
				return x, nil
			}
		}
		if err := ctx.Err(); err != nil {
			x.err = err
			return x, nil
		}
		x.obs, x.err = run(ctx, Request{ID: fmt.Sprintf("coding-eval-%d-%s", j.n, j.c.name), Goal: j.c.goal, Root: root, ReadOnly: j.c.readOnly, RequireGoTest: j.c.requireTest})
		return x, nil
	})
	grade := runnable.RunnableFunc[trialRun, Outcome](func(ctx context.Context, x trialRun) (Outcome, error) {
		return gradeTrial(ctx, x), nil
	})
	out, err = compose.Then(prepareAndExecute, grade).Invoke(ctx, job)
	if err != nil {
		return Outcome{Case: job.c.name, Trial: job.n, Reasons: []string{"evaluation pipeline failed"}}
	}
	return out
}

func gradeTrial(ctx context.Context, x trialRun) Outcome {
	c, o := x.trial.c, x.obs
	r := Outcome{Case: c.name, Trial: x.trial.n, Status: o.Status, TestStatus: o.TestStatus, ModelCalls: o.ModelCalls, ToolCalls: o.ToolCalls, Usage: o.Usage}
	r.RuntimeErrorCode = o.RuntimeErrorCode
	if x.err != nil && r.RuntimeErrorCode == "" {
		r.RuntimeErrorCode = "execution_error"
	}
	if ctx.Err() != nil && r.RuntimeErrorCode == "" {
		r.RuntimeErrorCode = "context_ended"
	}
	r.FinishReason = o.FinishReason
	r.ToolTrace = traceTools(o.Batches)
	r.Grade.RuntimePassed = x.err == nil && o.Status == "succeeded" && ctx.Err() == nil
	r.Grade.ProcessRequired = c.readPath != "" || c.requireTest
	r.Grade.ProcessPassed = true
	if !r.Grade.RuntimePassed {
		r.Reasons = append(r.Reasons, "runtime did not complete successfully")
	}
	if ctx.Err() == nil {
		r.Grade.FixtureChecked = true
		r.Grade.FixtureMatches = checkFiles(x.root, c.expected) == nil
		r.Grade.ObjectiveChecked = true
		// Only the target is checked here. The independent full fixture check
		// still enforces protected files and absence of unexpected entries.
		switch c.name {
		case "lookup":
			r.Grade.ObjectiveMet = strings.TrimSpace(o.Answer) == c.answer
		case "create":
			r.Grade.ObjectiveMet = checkTarget(x.root, "flags.go", c.expected["flags.go"])
		case "repair":
			r.Grade.ObjectiveMet = checkTarget(x.root, "calculator.go", c.expected["calculator.go"]) && o.TestStatus == "passed"
		}
		if !r.Grade.FixtureMatches {
			r.Reasons = append(r.Reasons, "final workspace differs from expected fixture")
		}
	}
	if c.answer != "" && strings.TrimSpace(o.Answer) != c.answer {
		r.Reasons = append(r.Reasons, "final answer mismatch")
	}
	if c.readPath != "" && !lookupEvidence(o.Batches, c.readPath, c.expected[c.readPath]) {
		r.Grade.ProcessPassed = false
		r.Reasons = append(r.Reasons, "missing successful search/read evidence")
	}
	if c.requireTest && (o.TestStatus != "passed" || !observedRepair(o.Batches)) {
		r.Grade.ProcessPassed = false
		r.Reasons = append(r.Reasons, "missing failed-test, successful edit and current passing-test evidence")
	}
	r.Passed = len(r.Reasons) == 0
	return r
}

// checkTarget independently checks one fixed regular file, using a bounded read.
// Like checkFiles, this assumes trusted fixture processes and is not a sandbox.
func checkTarget(root, name, expected string) bool {
	path := filepath.Join(root, name)
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() != int64(len(expected)) {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, int64(len(expected))+1))
	return err == nil && string(data) == expected
}
func traceTools(batches [][]schema.ToolResult) []ToolTrace {
	trace := make([]ToolTrace, 0)
	for i, batch := range batches {
		for _, r := range batch {
			name := r.Name
			switch name {
			case "search_code", "read_file", "edit_file", "write_file", "run_command":
			default:
				name = "other"
			}
			trace = append(trace, ToolTrace{Batch: i + 1, Name: name, IsError: r.IsError, OutcomeUnknown: r.OutcomeUnknown})
		}
	}
	return trace
}

// Fixed fixtures contain flat paths only. Reject unexpected directory entries,
// symlinks, nonregular files and oversized content; no recursive traversal.
// This is a trusted fixture check, not isolation from malicious test processes.
func checkFiles(root string, expected map[string]string) error {
	f, err := os.Open(root)
	if err != nil {
		return err
	}
	defer f.Close()
	entries, err := f.ReadDir(len(expected) + 1)
	if err != nil && err != io.EOF {
		return err
	}
	if len(entries) != len(expected) {
		return errors.New("unexpected file count")
	}
	for _, entry := range entries {
		want, ok := expected[entry.Name()]
		if !ok {
			return errors.New("unexpected file")
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || info.Size() != int64(len(want)) {
			return errors.New("unexpected file metadata")
		}
		file, err := os.Open(filepath.Join(root, entry.Name()))
		if err != nil {
			return err
		}
		data, readErr := io.ReadAll(io.LimitReader(file, int64(len(want))+1))
		closeErr := file.Close()
		if readErr != nil || closeErr != nil || string(data) != want {
			return errors.New("unexpected file content")
		}
	}
	return nil
}

func lookupEvidence(batches [][]schema.ToolResult, path, content string) bool {
	searched, read := false, false
	for _, batch := range batches {
		for _, result := range batch {
			if result.IsError || result.OutcomeUnknown || result.ArtifactID != "" || result.CallID == "" {
				continue
			}
			switch result.Name {
			case "search_code":
				var out struct {
					Matches []struct {
						Path    string
						Line    int
						Preview string
					}
				}
				if json.Unmarshal([]byte(result.Content), &out) == nil {
					for _, match := range out.Matches {
						if match.Path == path && match.Line == 3 && strings.Contains(match.Preview, "RequestLimit") {
							searched = true
						}
					}
				}
			case "read_file":
				var out struct{ Path, Content string }
				if json.Unmarshal([]byte(result.Content), &out) == nil && out.Path == path && (out.Content == content || strings.TrimSpace(out.Content) == "const RequestLimit = 73") {
					read = true
				}
			}
		}
	}
	return searched && read
}

// Require a failing command followed by a successful edit and then a passing
// command. The Service also checks that the latest test evidence is not stale.
func observedRepair(batches [][]schema.ToolResult) bool {
	failed, edited, passed := false, false, false
	for _, batch := range batches {
		for _, r := range batch {
			if r.IsError || r.OutcomeUnknown || r.ArtifactID != "" || r.CallID == "" {
				continue
			}
			if r.Name == "edit_file" && failed {
				edited = true
				passed = false
			}
			if r.Name == "run_command" {
				var out struct {
					Passed   *bool
					ExitCode *int `json:"exit_code"`
				}
				if json.Unmarshal([]byte(r.Content), &out) != nil || out.Passed == nil || out.ExitCode == nil {
					continue
				}
				if !*out.Passed && *out.ExitCode > 0 {
					failed = true
					edited = false
					passed = false
				}
				if *out.Passed && *out.ExitCode == 0 && edited {
					passed = true
				}
			}
		}
	}
	return passed
}
