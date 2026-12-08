package evaluation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	"hino/harness/runtime"
	"hino/schema"
)

func evidence(name, path, content string) runtime.StepRecord {
	args, _ := json.Marshal(map[string]string{"path": path})
	data, _ := json.Marshal(map[string]string{"path": path, "content": content})
	return runtime.StepRecord{Message: schema.Message{Role: schema.RoleAssistant, ToolCalls: []schema.ToolCall{{ID: "call", Name: name, Arguments: string(args)}}}, ToolResults: []schema.ToolResult{{CallID: "call", Name: name, Content: string(data)}}}
}
func successful(c Case) runtime.RunResult {
	r := runtime.RunResult{Status: runtime.RunSucceeded, Answer: c.Expected, ModelCalls: 3, ToolCalls: 2, Usage: schema.TokenUsage{InputTokens: 10, OutputTokens: 2}, ModelAttempts: []runtime.ModelAttempt{{ModelCall: 1, Duration: time.Second}}}
	if c.NeedConfig {
		r.Steps = append(r.Steps, evidence("read_config", ConfigName, ConfigContent))
	}
	if c.NeedLog {
		r.Steps = append(r.Steps, evidence("read_log", LogName, LogContent))
	}
	return r
}

func TestGrade(t *testing.T) {
	c := Cases()[2]
	for _, tc := range []struct {
		name   string
		change func(*runtime.RunResult)
		runErr error
		want   bool
	}{
		{name: "success", change: func(r *runtime.RunResult) {}, want: true},
		{name: "wrong answer", change: func(r *runtime.RunResult) { r.Answer = "19473|other" }},
		{name: "guessed answer", change: func(r *runtime.RunResult) { r.Steps = nil }},
		{name: "failed tool", change: func(r *runtime.RunResult) { r.Steps[0].ToolResults[0].IsError = true }},
		{name: "wrong call id", change: func(r *runtime.RunResult) { r.Steps[0].ToolResults[0].CallID = "other" }},
		{name: "wrong call arguments", change: func(r *runtime.RunResult) { r.Steps[0].Message.ToolCalls[0].Arguments = `{"path":"wrong.json"}` }},
		{name: "wrong result path", change: func(r *runtime.RunResult) {
			r.Steps[0].ToolResults[0].Content = `{"path":"wrong.json","content":"{\"port\":19473}"}`
		}},
		{name: "wrong configuration content", change: func(r *runtime.RunResult) {
			r.Steps[0] = evidence("read_config", ConfigName, `{"port":80,"note":"19473"}`)
		}},
		{name: "wrong log content", change: func(r *runtime.RunResult) { r.Steps[1] = evidence("read_log", LogName, "[INFO] EVAL_BIND_42") }},
		{name: "wrong tool name", change: func(r *runtime.RunResult) { r.Steps[0].ToolResults[0].Name = "read_log" }},
		{name: "offloaded content", change: func(r *runtime.RunResult) { r.Steps[0].ToolResults[0].ArtifactID = "artifact-123" }},
		{name: "runtime failed", change: func(r *runtime.RunResult) { r.Status = runtime.RunFailed }},
		{name: "runtime error", change: func(r *runtime.RunResult) {}, runErr: errors.New("failed")},
		{name: "recovered tool error", change: func(r *runtime.RunResult) {
			bad := evidence("read_config", ConfigName, ConfigContent)
			bad.ToolResults[0].IsError = true
			r.Steps = append([]runtime.StepRecord{bad}, r.Steps...)
		}, want: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := successful(c)
			tc.change(&r)
			o := Grade(c, r, tc.runErr)
			if o.Passed != tc.want {
				t.Fatalf("outcome %+v", o)
			}
			if (len(o.Reasons) == 0) != o.Passed {
				t.Fatal("missing/extra reasons")
			}
			if o.ModelCalls != 3 || o.Usage.TotalTokens() != 12 || o.Metrics.ObservedModelAttempts != 1 {
				t.Fatal("metrics lost", o)
			}
		})
	}
}

func TestRun(t *testing.T) {
	cases := Cases()
	seen := map[string]bool{}
	calls := 0
	r, err := Run(context.Background(), cases, 2, func(_ context.Context, id, goal string) (runtime.RunResult, error) {
		if seen[id] {
			t.Fatal("duplicate run ID", id)
		}
		seen[id] = true
		c := cases[calls%len(cases)]
		calls++
		if c.Goal != goal {
			t.Fatal("incorrect goal")
		}
		if c.Name == "startup-error" {
			return runtime.RunResult{Status: runtime.RunSucceeded, Answer: c.Expected}, nil
		}
		return successful(c), nil
	})
	if err != nil || r.Executed != 6 || r.Planned != 6 || r.Passed != 4 || r.SuccessRate != float64(4)/6 || len(r.Outcomes) != 6 {
		t.Fatal(r, err)
	}
	if r.Outcomes[3].Trial != 2 {
		t.Fatal("trial numbering")
	}
}

func TestRunCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	calls := 0
	r, err := Run(ctx, Cases(), 1, func(_ context.Context, id, goal string) (runtime.RunResult, error) {
		calls++
		cancel()
		return runtime.RunResult{Status: runtime.RunCanceled}, context.Canceled
	})
	if !errors.Is(err, context.Canceled) || calls != 1 || r.Executed != 1 || r.Planned != 3 || r.Passed != 0 {
		t.Fatal(r, err, calls)
	}
	for _, repeat := range []int{0, 21} {
		if _, err := Run(context.Background(), Cases(), repeat, func(context.Context, string, string) (runtime.RunResult, error) {
			return runtime.RunResult{}, fmt.Errorf("unexpected")
		}); err == nil {
			t.Fatal("invalid repeat accepted")
		}
	}
}
