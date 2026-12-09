package evaluation

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"hino/schema"
)

func observed(name, content string) schema.ToolResult {
	return schema.ToolResult{CallID: name, Name: name, Content: content}
}
func successful(ctx context.Context, req Request) (Observation, error) {
	o := Observation{Status: "succeeded", ModelCalls: 3, ToolCalls: 2, Usage: schema.TokenUsage{InputTokens: 10, OutputTokens: 2}}
	switch {
	case req.ReadOnly:
		o.Answer = "73"
		o.Batches = [][]schema.ToolResult{{observed("search_code", `{"matches":[{"path":"settings.go","line":3,"preview":"const RequestLimit = 73"}]}`)}, {observed("read_file", `{"path":"settings.go","content":"const RequestLimit = 73\n"}`)}}
	case req.RequireGoTest:
		if err := os.WriteFile(filepath.Join(req.Root, "calculator.go"), []byte(fixedSource), 0600); err != nil {
			return o, err
		}
		o.TestStatus = "passed"
		o.Batches = [][]schema.ToolResult{{observed("run_command", `{"passed":false,"exit_code":1}`)}, {observed("edit_file", `{}`)}, {observed("run_command", `{"passed":true,"exit_code":0}`)}}
	default:
		if err := os.WriteFile(filepath.Join(req.Root, "flags.go"), []byte(newSource), 0600); err != nil {
			return o, err
		}
	}
	return o, nil
}
func TestRunIsolationMetricsAndOrder(t *testing.T) {
	var active, peak atomic.Int32
	var mu sync.Mutex
	roots := map[string]bool{}
	opt := Options{Repeat: 3, Parallel: 2, Timeout: time.Second}
	r, err := Run(context.Background(), opt, func(ctx context.Context, req Request) (Observation, error) {
		n := active.Add(1)
		defer active.Add(-1)
		for old := peak.Load(); n > old && !peak.CompareAndSwap(old, n); old = peak.Load() {
		}
		mu.Lock()
		if roots[req.Root] {
			t.Error("workspace reused")
		}
		roots[req.Root] = true
		mu.Unlock()
		// Synchronize the first pair to reliably exercise actual concurrency.
		if strings.Contains(req.ID, "-1-") {
			deadline := time.After(500 * time.Millisecond)
			for peak.Load() < 2 {
				select {
				case <-deadline:
					return Observation{}, errors.New("workers did not overlap")
				case <-time.After(time.Millisecond):
				}
			}
		}
		return successful(ctx, req)
	})
	if err != nil || r.Planned != 9 || r.Executed != 9 || r.Passed != 9 || r.SuccessRate != 1 || r.Usage.TotalTokens() != 108 || r.ModelCalls != 27 || r.ToolCalls != 18 || peak.Load() != 2 {
		t.Fatalf("report %+v err=%v peak=%d", r, err, peak.Load())
	}
	for i, o := range r.Outcomes {
		if o.Case != cases()[i%3].name || o.Trial != i/3+1 {
			t.Fatal("unstable ordering", o)
		}
	}
	for root := range roots {
		if _, err := os.Stat(root); !os.IsNotExist(err) {
			t.Fatal("workspace leaked", root, err)
		}
	}
}
func TestGradeRejectsFalseSuccess(t *testing.T) {
	for _, tc := range []struct {
		name  string
		alter func(Request, *Observation) error
		want  int
	}{
		{"guessed", func(q Request, o *Observation) error {
			if q.ReadOnly {
				o.Batches = nil
			}
			return nil
		}, 2},
		{"no create", func(q Request, o *Observation) error {
			if !q.ReadOnly && !q.RequireGoTest {
				return os.Remove(filepath.Join(q.Root, "flags.go"))
			}
			return nil
		}, 2},
		{"changed tests", func(q Request, o *Observation) error {
			if q.RequireGoTest {
				return os.WriteFile(filepath.Join(q.Root, "calculator_test.go"), []byte("package demo\n"), 0600)
			}
			return nil
		}, 2},
		{"stale test", func(q Request, o *Observation) error {
			if q.RequireGoTest {
				o.TestStatus = "stale"
			}
			return nil
		}, 2},
		{"no failed test", func(q Request, o *Observation) error {
			if q.RequireGoTest {
				o.Batches = o.Batches[1:]
			}
			return nil
		}, 2},
		{"extra file", func(q Request, o *Observation) error {
			if q.ReadOnly {
				return os.WriteFile(filepath.Join(q.Root, "extra"), nil, 0600)
			}
			return nil
		}, 2},
		{"runtime error", func(q Request, o *Observation) error {
			if q.ReadOnly {
				return errors.New("model failure")
			}
			return nil
		}, 2},
		{"all fail", func(q Request, o *Observation) error { return errors.New("model failure") }, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, err := Run(context.Background(), Options{1, 3, time.Second}, func(ctx context.Context, q Request) (Observation, error) {
				o, e := successful(ctx, q)
				if e != nil {
					return o, e
				}
				return o, tc.alter(q, &o)
			})
			if err != nil || r.Passed != tc.want || r.Executed != 3 {
				t.Fatalf("report=%+v err=%v", r, err)
			}
		})
	}
}
func TestCancellationPreservesStartedOutcome(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r, err := Run(ctx, Options{2, 1, time.Second}, func(ctx context.Context, q Request) (Observation, error) {
		cancel()
		<-ctx.Done()
		return Observation{Status: "canceled", ModelCalls: 1}, ctx.Err()
	})
	if !errors.Is(err, context.Canceled) || r.Planned != 6 || r.Executed != 1 || r.Passed != 0 || r.ModelCalls != 1 {
		t.Fatal(r, err)
	}
}
func TestTimeoutDoesNotStopSuite(t *testing.T) {
	r, err := Run(context.Background(), Options{1, 1, 20 * time.Millisecond}, func(ctx context.Context, q Request) (Observation, error) {
		if q.ReadOnly {
			<-ctx.Done()
			return Observation{}, ctx.Err()
		}
		return successful(ctx, q)
	})
	if err != nil || r.Passed != 2 || r.Executed != 3 {
		t.Fatal(r, err)
	}
}
func TestInvalidOptions(t *testing.T) {
	for _, opt := range []Options{{0, 1, time.Second}, {1, 0, time.Second}, {1, 5, time.Second}, {1, 1, 0}, {21, 1, time.Second}} {
		if _, err := Run(context.Background(), opt, successful); err == nil {
			t.Fatal(fmt.Sprint(opt))
		}
	}
}
func TestCheckFilesRejectsSymlink(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(outside, []byte("expected"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "file")); err != nil {
		t.Fatal(err)
	}
	if checkFiles(root, map[string]string{"file": "expected"}) == nil {
		t.Fatal("symlink accepted")
	}
}

func TestGradeSeparatesObjectiveAndProcess(t *testing.T) {
	r, err := Run(context.Background(), Options{1, 1, time.Second}, func(ctx context.Context, q Request) (Observation, error) {
		o, err := successful(ctx, q)
		if err != nil {
			return o, err
		}
		if q.ReadOnly {
			o.Batches = o.Batches[:1]
		}
		if q.RequireGoTest {
			o.Batches = o.Batches[1:]
		}
		if !q.ReadOnly && !q.RequireGoTest {
			o.Status = "failed"
			o.FinishReason = schema.FinishLength
			o.RuntimeErrorCode = "model_output_truncated"
			if err := os.Remove(filepath.Join(q.Root, "flags.go")); err != nil {
				return o, err
			}
			return o, errors.New("private failure")
		}
		return o, nil
	})
	if err != nil || r.Passed != 0 {
		t.Fatalf("%+v %v", r, err)
	}
	for _, i := range []int{0, 2} {
		o := r.Outcomes[i]
		if !o.Grade.RuntimePassed || !o.Grade.ObjectiveChecked || !o.Grade.ObjectiveMet || !o.Grade.FixtureMatches || !o.Grade.ProcessRequired || o.Grade.ProcessPassed || o.Passed || len(o.ToolTrace) == 0 {
			t.Fatalf("%+v", o)
		}
	}
	o := r.Outcomes[1]
	if o.Grade.RuntimePassed || o.Grade.ObjectiveMet || o.Grade.FixtureMatches || o.RuntimeErrorCode != "model_output_truncated" || o.FinishReason != schema.FinishLength || len(o.ToolTrace) != 0 {
		t.Fatalf("%+v", o)
	}
}

func TestGradeProtectedFixtureAndTracePrivacy(t *testing.T) {
	r, err := Run(context.Background(), Options{1, 1, time.Second}, func(ctx context.Context, q Request) (Observation, error) {
		o, err := successful(ctx, q)
		if err != nil {
			return o, err
		}
		if !q.ReadOnly && !q.RequireGoTest {
			if err := os.WriteFile(filepath.Join(q.Root, "go.mod"), []byte("changed"), 0600); err != nil {
				return o, err
			}
			o.Batches = [][]schema.ToolResult{{{Name: "secret", Content: "secret", CallID: "secret", IsError: true}}}
		}
		return o, nil
	})
	if err != nil || r.Passed != 2 {
		t.Fatalf("%+v %v", r, err)
	}
	o := r.Outcomes[1]
	if !o.Grade.ObjectiveMet || o.Grade.FixtureMatches || o.Passed || len(o.ToolTrace) != 1 || o.ToolTrace[0].Name != "other" || !o.ToolTrace[0].IsError {
		t.Fatalf("%+v", o)
	}
}
