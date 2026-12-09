package builtin

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"hino/components/structured"
	"hino/components/tool"
	"hino/schema"
)

func TestWorkspaceWriteFile(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	outside := t.TempDir()
	writeTestFile(t, root, "src/existing.go", []byte("old"))
	writeTestFile(t, outside, "outside.go", []byte("outside"))
	for name, target := range map[string]string{"alias": "src", "escape": outside, "dangling": "missing"} {
		if err := os.Symlink(target, filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
	}
	w, err := NewWorkspace(root)
	if err != nil {
		t.Fatal(err)
	}
	content := "package demo\r\n// 中文\r\n"
	out, err := w.WriteFile(ctx, "src/new.go", content)
	if err != nil || !out.Created || out.Path != "src/new.go" || out.BytesWritten != len(content) {
		t.Fatalf("%+v %v", out, err)
	}
	read, err := w.ReadFile(ctx, "src/new.go", 0, 0)
	if err != nil || read.TotalLines != 2 {
		t.Fatalf("%+v %v", read, err)
	}
	b, err := os.ReadFile(filepath.Join(root, "src/new.go"))
	if err != nil || string(b) != content {
		t.Fatalf("%q %v", b, err)
	}
	if _, err := w.WriteFile(ctx, "empty", ""); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		path, content string
		want          error
	}{
		{"src/existing.go", "new", ErrWriteExists}, {"src/new.go", "new", ErrWriteExists}, {"src", "new", ErrWriteExists}, {"dangling", "new", ErrWriteExists},
		{"missing/new.go", "new", ErrWriteParentMissing}, {"alias/new.go", "new", ErrEditSymlink}, {"escape/new.go", "new", ErrEditSymlink},
		{"../escape.go", "new", ErrInvalidPath}, {".git/config", "new", ErrInvalidPath}, {"nul", "\x00", ErrInvalidWriteText},
	} {
		t.Run(tc.path, func(t *testing.T) {
			if _, err := w.WriteFile(ctx, tc.path, tc.content); !errors.Is(err, tc.want) {
				t.Fatalf("%v want %v", err, tc.want)
			}
		})
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := w.WriteFile(canceled, "canceled", "data"); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	for _, path := range []string{filepath.Join(outside, "new.go"), filepath.Join(root, "missing"), filepath.Join(root, "canceled"), filepath.Join(root, "src", "existing.go", "new.go")} {
		if _, err := os.Stat(path); err == nil {
			t.Fatalf("unexpected path %s", path)
		}
	}
	b, err = os.ReadFile(filepath.Join(root, "src/existing.go"))
	if err != nil || string(b) != "old" {
		t.Fatalf("%q %v", b, err)
	}
	assertNoStageFiles(t, root)
	assertNoStageFiles(t, filepath.Join(root, "src"))
}

func TestWriteFileExecutor(t *testing.T) {
	for _, tc := range []struct {
		mode             tool.PermissionMode
		approve, allowed bool
	}{{tool.ModeReadOnly, false, false}, {tool.ModeApproval, false, false}, {tool.ModeApproval, true, true}, {tool.ModeAuto, false, true}} {
		t.Run(string(tc.mode)+map[bool]string{true: "-approved", false: ""}[tc.approve], func(t *testing.T) {
			root := t.TempDir()
			w, err := NewWorkspace(root)
			if err != nil {
				t.Fatal(err)
			}
			writer, err := NewWriteFileTool(structured.NewSchemaRegistry(), w)
			if err != nil {
				t.Fatal(err)
			}
			reg := tool.NewRegistry()
			if err := reg.Register(writer); err != nil {
				t.Fatal(err)
			}
			policy, err := tool.NewModePolicy(tc.mode)
			if err != nil {
				t.Fatal(err)
			}
			approvals := 0
			executor, err := tool.NewExecutor(reg, tool.ExecutorConfig{Permission: policy, Approve: func(_ context.Context, _ schema.ToolInfo, _ schema.ToolCall) (bool, error) {
				approvals++
				return tc.approve, nil
			}})
			if err != nil {
				t.Fatal(err)
			}
			if (len(executor.Infos()) == 0) != (tc.mode == tool.ModeReadOnly) {
				t.Fatal("incorrect advertised tools")
			}
			run := func(args string) schema.ToolResult {
				t.Helper()
				r, err := executor.Execute(context.Background(), []schema.ToolCall{{ID: "1", Name: "write_file", Arguments: args}})
				if err != nil || len(r) != 1 {
					t.Fatalf("%+v %v", r, err)
				}
				return r[0]
			}
			r := run(`{"path":"new.go","content":""}`)
			p := filepath.Join(root, "new.go")
			if !tc.allowed {
				if !r.IsError || r.OutcomeUnknown {
					t.Fatalf("%+v", r)
				}
				if _, err := os.Lstat(p); !os.IsNotExist(err) {
					t.Fatalf("unexpected file %v", err)
				}
			} else {
				var out WriteFileOutput
				if r.IsError || json.Unmarshal([]byte(r.Content), &out) != nil || !out.Created || out.BytesWritten != 0 {
					t.Fatalf("%+v", r)
				}
				r = run(`{"path":"new.go","content":"overwrite"}`)
				if !r.IsError || r.OutcomeUnknown || r.Content != string(ErrWriteExists) {
					t.Fatalf("%+v", r)
				}
				b, err := os.ReadFile(p)
				if err != nil || len(b) != 0 {
					t.Fatalf("%q %v", b, err)
				}
			}
			if tc.mode != tool.ModeApproval && approvals != 0 {
				t.Fatalf("unexpected approvals %d", approvals)
			}
		})
	}
}
