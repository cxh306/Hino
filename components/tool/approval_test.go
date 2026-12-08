package tool

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"

	"hino/schema"
)

func TestModeApprovalExecution(t *testing.T) {
	p, _ := NewModePolicy(ModeApproval)
	for _, tc := range []struct {
		name    string
		approve bool
		err     error
		absent  bool
		want    int32
	}{
		{name: "allow", approve: true, want: 1}, {name: "reject"}, {name: "error", approve: true, err: errors.New("unavailable")}, {name: "no callback", absent: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var sideEffects, prompts atomic.Int32
			write := newExecutorMockTool("edit_file", true, func(_ context.Context, args string) (string, error) { sideEffects.Add(1); return args, nil })
			write.info.Capability = schema.CapabilityWrite
			read := newExecutorMockTool("read_file", true, mockSuccess)
			read.info.Capability = schema.CapabilityRead
			call := schema.ToolCall{ID: "a", Name: "edit_file", Arguments: `{"file":"a.go"}`}
			cfg := ExecutorConfig{Permission: p}
			if !tc.absent {
				cfg.Approve = func(_ context.Context, info schema.ToolInfo, got schema.ToolCall) (bool, error) {
					prompts.Add(1)
					if got != call || info.Capability != schema.CapabilityWrite {
						t.Error("wrong approval", got, info)
					}
					if sideEffects.Load() != 0 {
						t.Error("executed before approval")
					}
					return tc.approve, tc.err
				}
			}
			e := newTestExecutor(t, cfg, write, read)
			infos := e.Infos()
			if len(infos) != 2 || infos[0].Name != "edit_file" || infos[0].ParallelSafe {
				t.Fatal(infos)
			}
			results, err := e.Execute(context.Background(), []schema.ToolCall{call, {ID: "b", Name: "read_file", Arguments: `{}`}})
			if err != nil || len(results) != 2 || results[0].IsError != (tc.want == 0) || results[1].IsError || sideEffects.Load() != tc.want {
				t.Fatal(results, err, sideEffects.Load())
			}
			if !tc.absent && prompts.Load() != 1 {
				t.Fatal(prompts.Load())
			}
		})
	}
}

func TestApprovalCanceledBeforeExecution(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	p, _ := NewModePolicy(ModeApproval)
	var ran atomic.Bool
	write := newExecutorMockTool("edit_file", false, func(context.Context, string) (string, error) { ran.Store(true); return "bad", nil })
	write.info.Capability = schema.CapabilityWrite
	e := newTestExecutor(t, ExecutorConfig{Permission: p, Approve: func(context.Context, schema.ToolInfo, schema.ToolCall) (bool, error) { cancel(); return true, nil }}, write)
	_, err := e.Execute(ctx, makeCalls("edit_file", 1))
	if !errors.Is(err, context.Canceled) || ran.Load() {
		t.Fatal(err, ran.Load())
	}
}

func TestApprovalIsPerCall(t *testing.T) {
	p, _ := NewModePolicy(ModeApproval)
	var count, ran int
	w := newExecutorMockTool("edit_file", true, func(context.Context, string) (string, error) { ran++; return "ok", nil })
	w.info.Capability = schema.CapabilityWrite
	e := newTestExecutor(t, ExecutorConfig{Permission: p, Approve: func(context.Context, schema.ToolInfo, schema.ToolCall) (bool, error) { count++; return count == 1, nil }}, w)
	results, err := e.Execute(context.Background(), makeCalls("edit_file", 2))
	if err != nil || len(results) != 2 || results[0].IsError || !results[1].IsError || count != 2 || ran != 1 {
		t.Fatal(results, err, count, ran)
	}
	readonly, _ := NewModePolicy(ModeReadOnly)
	r := newTestExecutor(t, ExecutorConfig{Permission: readonly, Approve: func(context.Context, schema.ToolInfo, schema.ToolCall) (bool, error) {
		t.Fatal("readonly must not ask")
		return true, nil
	}}, w)
	if len(r.Infos()) != 0 {
		t.Fatal("write exposed")
	}
	results, err = r.Execute(context.Background(), makeCalls("edit_file", 1))
	if err != nil || len(results) != 1 || !results[0].IsError || ran != 1 {
		t.Fatal(results, err, ran)
	}
}
