package tool

import (
	"context"
	"sync/atomic"
	"testing"

	"hino/schema"
)

func TestExecutorPermission(t *testing.T) {
	for _, parallel := range []bool{true, false} {
		var ran, denied atomic.Int32
		p, err := NewAllowlist([]string{"read_log"})
		if err != nil {
			t.Fatal(err)
		}
		e := newTestExecutor(t, ExecutorConfig{MaxConcurrent: 4, Permission: p},
			newExecutorMockTool("read_log", parallel, func(context.Context, string) (string, error) { ran.Add(1); return "ok", nil }),
			newExecutorMockTool("edit_file", true, func(context.Context, string) (string, error) { denied.Add(1); return "BAD", nil }),
		)
		infos := e.Infos()
		if len(infos) != 1 || infos[0].Name != "read_log" {
			t.Fatalf("unexpected infos: %+v", infos)
		}
		calls := []schema.ToolCall{
			{ID: "1", Name: "edit_file", Arguments: `{}`},
			{ID: "2", Name: "read_log", Arguments: `{}`},
			{ID: "3", Name: "unknown", Arguments: `{}`},
			{ID: "4", Name: "read_log", Arguments: `{}`},
		}
		results, err := e.Execute(context.Background(), calls)
		if err != nil || len(results) != len(calls) {
			t.Fatal(results, err)
		}
		if denied.Load() != 0 || ran.Load() != 2 {
			t.Fatal("unexpected side effects", denied.Load(), ran.Load())
		}
		for i, result := range results {
			if result.CallID != calls[i].ID || result.Name != calls[i].Name {
				t.Fatal("lost tool protocol", result)
			}
			if i == 0 || i == 2 {
				if !result.IsError || result.Content != ErrPermissionDenied.Error() {
					t.Fatal(result)
				}
			} else if result.IsError || result.Content != "ok" {
				t.Fatal(result)
			}
		}
	}
}

func TestExecutorPermissionDenyAllAndLegacy(t *testing.T) {
	for _, tc := range []struct {
		policy  *PermissionPolicy
		allowed bool
	}{
		{&PermissionPolicy{}, false}, {nil, true},
	} {
		e := newTestExecutor(t, ExecutorConfig{Permission: tc.policy}, newExecutorMockTool("echo", true, mockSuccess))
		results, err := e.Execute(context.Background(), makeCalls("echo", 1))
		if err != nil || len(results) != 1 || results[0].IsError == tc.allowed {
			t.Fatal(results, err)
		}
		if (len(e.Infos()) == 1) != tc.allowed {
			t.Fatal("incorrect tool exposure")
		}
	}
}
