package builtin

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"hino/components/structured"
	"hino/components/tool"
	"hino/schema"
)

func TestWorkspaceEditFile(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	outside := t.TempDir()
	writeTestFile(t, root, "src/a.go", []byte("package a\r\n// old 中文\r\n"))
	writeTestFile(t, outside, "a.go", []byte("secret"))
	writeTestFile(t, root, ".git/config", []byte("secret"))
	writeTestFile(t, root, "duplicate", []byte("aaa"))
	writeTestFile(t, root, "binary", []byte{0, 1})
	path := filepath.Join(root, "src/a.go")
	if err := os.Chmod(path, 0750); err != nil {
		t.Fatal(err)
	}
	for name, target := range map[string]string{"inside": "src/a.go", "outside": filepath.Join(outside, "a.go"), "alias": "src"} {
		if err := os.Symlink(target, filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
	}
	w, err := NewWorkspace(root)
	if err != nil {
		t.Fatal(err)
	}
	out, err := w.EditFile(ctx, "src/a.go", "old 中文", "new")
	if err != nil || out.Path != "src/a.go" || out.Replacements != 1 || out.BytesBefore != len("package a\r\n// old 中文\r\n") || out.BytesAfter != len("package a\r\n// new\r\n") {
		t.Fatalf("%+v %v", out, err)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "package a\r\n// new\r\n" {
		t.Fatalf("%q %v", data, err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0750 {
		t.Fatalf("mode %+v %v", info, err)
	}
	for _, tc := range []struct {
		path, old string
		want      error
	}{
		{"src/a.go", "missing", ErrEditNotFound}, {"duplicate", "aa", ErrEditAmbiguous}, {"binary", "y", ErrInvalidText},
		{"../a.go", "secret", ErrInvalidPath}, {"src/../src/a.go", "new", ErrInvalidPath}, {filepath.Join(outside, "a.go"), "secret", ErrInvalidPath}, {".git/config", "secret", ErrInvalidPath},
		{"inside", "new", ErrEditSymlink}, {"outside", "secret", ErrEditSymlink}, {"alias/a.go", "new", ErrEditSymlink}, {"src", "new", ErrNotRegularFile}, {"missing", "a", nil},
	} {
		t.Run(tc.path, func(t *testing.T) {
			_, err := w.EditFile(ctx, tc.path, tc.old, "x")
			if err == nil || (tc.want != nil && !errors.Is(err, tc.want)) {
				t.Fatalf("%v", err)
			}
		})
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := w.EditFile(canceled, "src/a.go", "new", "x"); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	for path, want := range map[string]string{path: "package a\r\n// new\r\n", filepath.Join(outside, "a.go"): "secret", filepath.Join(root, ".git/config"): "secret", filepath.Join(root, "duplicate"): "aaa"} {
		b, err := os.ReadFile(path)
		if err != nil || string(b) != want {
			t.Fatalf("%s %q %v", path, b, err)
		}
	}
	entries, err := os.ReadDir(filepath.Join(root, "src"))
	if err != nil || len(entries) != 1 {
		t.Fatalf("temp leak: %v %v", entries, err)
	}
}

func TestWorkspaceEditConcurrent(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, root, "a.go", []byte("old"))
	w, err := NewWorkspace(root)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for _, text := range []string{"first", "second"} {
		wg.Add(1)
		go func(text string) {
			defer wg.Done()
			_, err := w.EditFile(context.Background(), "a.go", "old", text)
			results <- err
		}(text)
	}
	wg.Wait()
	close(results)
	success, missing := 0, 0
	for err := range results {
		switch {
		case err == nil:
			success++
		case errors.Is(err, ErrEditNotFound):
			missing++
		default:
			t.Fatal(err)
		}
	}
	if success != 1 || missing != 1 {
		t.Fatalf("success=%d missing=%d", success, missing)
	}
}

func TestEditFileExecutor(t *testing.T) {
	for _, tc := range []struct {
		mode    tool.PermissionMode
		approve bool
		allowed bool
	}{{tool.ModeReadOnly, false, false}, {tool.ModeApproval, false, false}, {tool.ModeApproval, true, true}, {tool.ModeAuto, false, true}} {
		t.Run(string(tc.mode)+map[bool]string{true: "-approved", false: ""}[tc.approve], func(t *testing.T) {
			root := t.TempDir()
			writeTestFile(t, root, "a.go", []byte("old"))
			w, err := NewWorkspace(root)
			if err != nil {
				t.Fatal(err)
			}
			editor, err := NewEditFileTool(structured.NewSchemaRegistry(), w)
			if err != nil {
				t.Fatal(err)
			}
			if editor.Info().Capability != schema.CapabilityWrite || editor.Info().ParallelSafe {
				t.Fatal("incorrect metadata")
			}
			reg := tool.NewRegistry()
			if err := reg.Register(editor); err != nil {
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
				t.Fatal("advertised wrong tools")
			}
			run := func(args string) schema.ToolResult {
				t.Helper()
				r, err := executor.Execute(context.Background(), []schema.ToolCall{{ID: "1", Name: "edit_file", Arguments: args}})
				if err != nil || len(r) != 1 {
					t.Fatalf("%+v %v", r, err)
				}
				return r[0]
			}
			r := run(`{"path":"a.go","old_string":"old","new_string":""}`)
			b, err := os.ReadFile(filepath.Join(root, "a.go"))
			if err != nil {
				t.Fatal(err)
			}
			if !tc.allowed {
				if !r.IsError || r.OutcomeUnknown || string(b) != "old" {
					t.Fatalf("denied: %+v %q", r, b)
				}
			} else {
				var out EditFileOutput
				if r.IsError || json.Unmarshal([]byte(r.Content), &out) != nil || out.Replacements != 1 || len(b) != 0 {
					t.Fatalf("allowed: %+v %q", r, b)
				}
				r = run(`{"path":"a.go","old_string":"old","new_string":"new"}`)
				if !r.IsError || r.OutcomeUnknown || r.Content != string(ErrEditNotFound) {
					t.Fatalf("recoverable: %+v", r)
				}
			}
			if tc.mode != tool.ModeApproval && approvals != 0 {
				t.Fatalf("unexpected approvals %d", approvals)
			}
		})
	}
}

func TestAtomicEditDetectsChangedTarget(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, root, "a.go", []byte("old"))
	parent, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	defer parent.Close()
	original, err := parent.Lstat("a.go")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "a.go"), []byte("external change"), 0600); err != nil {
		t.Fatal(err)
	}
	err = atomicEdit(context.Background(), parent, "a.go", original, []byte("old"), []byte("new"))
	if !errors.Is(err, ErrEditChanged) {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(root, "a.go"))
	if err != nil || string(b) != "external change" {
		t.Fatalf("%q %v", b, err)
	}
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 1 {
		t.Fatalf("temp leak: %v %v", entries, err)
	}
}
