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

func TestWorkspaceSearchCode(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	writeTestFile(t, root, "src/main.go", []byte("package main\nfunc needle() {}\n"))
	writeTestFile(t, outside, "secret.go", []byte("needle secret"))
	writeTestFile(t, root, ".git/config", []byte("needle hidden"))
	for path, target := range map[string]string{"escape.go": filepath.Join(outside, "secret.go"), "escape-dir": outside, "internal-link": "src/main.go"} {
		if err := os.Symlink(target, filepath.Join(root, path)); err != nil {
			t.Fatal(err)
		}
	}
	w, err := NewWorkspace(root)
	if err != nil {
		t.Fatal(err)
	}
	got, err := w.SearchCode(context.Background(), "needle", 0)
	if err != nil || got.Complete || got.SkippedFiles != 3 || len(got.Matches) != 1 || got.Matches[0].Path != "src/main.go" || got.Matches[0].Line != 2 {
		t.Fatalf("%+v %v", got, err)
	}
	read, err := w.ReadFile(context.Background(), got.Matches[0].Path, got.Matches[0].Line, got.Matches[0].Line)
	if err != nil || read.Content != "func needle() {}\n" {
		t.Fatalf("%+v %v", read, err)
	}
}

func TestSearchCodeExecutor(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, root, "main.go", []byte("needle\n"))
	w, err := NewWorkspace(root)
	if err != nil {
		t.Fatal(err)
	}
	search, err := NewSearchCodeTool(structured.NewSchemaRegistry(), w)
	if err != nil {
		t.Fatal(err)
	}
	if search.Info().Capability != schema.CapabilityRead || !search.Info().ParallelSafe {
		t.Fatal("invalid metadata")
	}
	reg := tool.NewRegistry()
	if err := reg.Register(search); err != nil {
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
		{ID: "1", Name: "search_code", Arguments: `{"query":"needle"}`},
		{ID: "2", Name: "search_code", Arguments: `{"query":"needle","max_results":101}`},
		{ID: "3", Name: "search_code", Arguments: `{"query":"   "}`},
	})
	if err != nil || len(results) != 3 {
		t.Fatalf("%+v %v", results, err)
	}
	var output SearchCodeOutput
	if results[0].IsError || json.Unmarshal([]byte(results[0].Content), &output) != nil || len(output.Matches) != 1 {
		t.Fatalf("%+v", results[0])
	}
	if !results[1].IsError || !results[2].IsError || results[2].OutcomeUnknown || results[2].Content != string(ErrInvalidSearch) {
		t.Fatalf("%+v", results[1:])
	}
	if _, err := NewSearchCodeTool(structured.NewSchemaRegistry(), nil); !errors.Is(err, ErrInvalidWorkspace) {
		t.Fatal(err)
	}
}
