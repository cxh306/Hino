package builtin

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"hino/components/structured"
	"hino/components/tool"
	"hino/schema"
)

func TestWorkspaceReadFile(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	writeTestFile(t, root, "src/main.go", []byte("package main\r\n\r\n// 中文\n"))
	writeTestFile(t, outside, "secret", []byte("secret"))
	writeTestFile(t, root, "binary", []byte{0, 65})
	writeTestFile(t, root, "invalid-utf8", []byte{255})
	writeTestFile(t, root, "large", []byte(strings.Repeat("x", maxSourceBytes+1)))
	if err := os.Symlink(filepath.Join(outside, "secret"), filepath.Join(root, "escape")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("src/main.go", filepath.Join(root, "inside")); err != nil {
		t.Fatal(err)
	}
	workspace, err := NewWorkspace(root)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	got, err := workspace.ReadFile(ctx, "src/main.go", 2, 3)
	if err != nil || got.Path != "src/main.go" || got.Content != "\r\n// 中文\n" || got.StartLine != 2 || got.EndLine != 3 || got.TotalLines != 3 || got.HasMore {
		t.Fatalf("got %+v, err %v", got, err)
	}
	if got, err := workspace.ReadFile(ctx, "inside", 1, 1); err != nil || got.Content != "package main\r\n" {
		t.Fatalf("internal symlink: %+v %v", got, err)
	}
	for _, tc := range []struct {
		path string
		want error
	}{
		{"../secret", ErrInvalidPath}, {"src/../src/main.go", ErrInvalidPath}, {filepath.Join(outside, "secret"), ErrInvalidPath},
		{"escape", nil}, {"missing", nil}, {"src", ErrNotRegularFile}, {"binary", ErrInvalidText}, {"invalid-utf8", ErrInvalidText}, {"large", ErrFileTooLarge},
	} {
		t.Run(tc.path, func(t *testing.T) {
			got, err := workspace.ReadFile(ctx, tc.path, 0, 0)
			if err == nil || (tc.want != nil && !errors.Is(err, tc.want)) || got.Content != "" {
				t.Fatalf("got %+v, err %v", got, err)
			}
		})
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := workspace.ReadFile(canceled, "src/main.go", 1, 1); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := NewWorkspace(filepath.Join(root, "missing")); err == nil {
		t.Fatal("missing root accepted")
	}
	if _, err := NewReadFileTool(structured.NewSchemaRegistry(), nil); !errors.Is(err, ErrInvalidWorkspace) {
		t.Fatal(err)
	}
}

func TestReadFileExecutor(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, root, "a.go", []byte("first\nsecond\n"))
	workspace, err := NewWorkspace(root)
	if err != nil {
		t.Fatal(err)
	}
	reader, err := NewReadFileTool(structured.NewSchemaRegistry(), workspace)
	if err != nil {
		t.Fatal(err)
	}
	if reader.Info().Capability != schema.CapabilityRead || !reader.Info().ParallelSafe {
		t.Fatal("incorrect tool metadata")
	}
	reg := tool.NewRegistry()
	if err := reg.Register(reader); err != nil {
		t.Fatal(err)
	}
	policy, err := tool.NewModePolicy(tool.ModeReadOnly)
	if err != nil {
		t.Fatal(err)
	}
	executor, err := tool.NewExecutor(reg, tool.ExecutorConfig{Permission: policy, MaxConcurrent: 2})
	if err != nil {
		t.Fatal(err)
	}
	results, err := executor.Execute(context.Background(), []schema.ToolCall{
		{ID: "1", Name: "read_file", Arguments: `{"path":"a.go"}`},
		{ID: "2", Name: "read_file", Arguments: `{"path":"a.go","start_line":2,"end_line":2}`},
		{ID: "3", Name: "read_file", Arguments: `{"path":"a.go","start_line":0}`},
		{ID: "4", Name: "read_file", Arguments: `{"path":"a.go","start_line":2,"end_line":1}`},
	})
	if err != nil || len(results) != 4 {
		t.Fatalf("%+v %v", results, err)
	}
	for i, want := range []string{"first\nsecond\n", "second\n"} {
		var output ReadFileOutput
		if results[i].IsError || json.Unmarshal([]byte(results[i].Content), &output) != nil || output.Content != want {
			t.Fatalf("result %+v", results[i])
		}
	}
	if !results[2].IsError || !results[3].IsError || results[2].OutcomeUnknown || results[3].OutcomeUnknown || results[3].Content != string(ErrInvalidLineRange) {
		t.Fatalf("error results %+v", results[2:])
	}
}
