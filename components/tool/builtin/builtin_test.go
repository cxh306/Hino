package builtin

import (
	"context"
	"encoding/json"
	"testing"

	"hino/components/structured"
	"hino/components/tool"
	"hino/schema"
)

func TestBuiltinToolsIntegration(t *testing.T) {
	configRoot := t.TempDir()
	logRoot := t.TempDir()

	writeTestFile(
		t,
		configRoot,
		"server.yaml",
		[]byte("port: 8090"),
	)

	writeTestFile(
		t,
		logRoot,
		"server.log",
		[]byte("INFO start\nERROR bind failed\n"),
	)

	schemaRegistry := structured.NewSchemaRegistry()

	tools, err := NewTools(
		schemaRegistry,
		Config{
			ConfigRoot: configRoot,
			LogRoot:    logRoot,
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	registry := tool.NewRegistry()

	for _, t2 := range tools {
		if err := registry.Register(context.Background(), t2); err != nil {
			t.Fatal(err)
		}
	}

	if registry.Len() != 3 {
		t.Fatalf("unexpected registry size: %d", registry.Len())
	}

	executor, err := tool.NewExecutor(
		registry,
		tool.ExecutorConfig{
			MaxConcurrent: 2,
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	calls := []schema.ToolCall{
		{ID: "call_001", Function: schema.FunctionCall{Name: "read_config", Arguments: `{"path":"server.yaml"}`}},
		{ID: "call_002", Function: schema.FunctionCall{Name: "read_log", Arguments: `{"path":"server.log","lines":1}`}},
		{ID: "call_003", Function: schema.FunctionCall{Name: "query_port", Arguments: `{"port":99999}`}},
	}

	results, err := executor.Execute(
		context.Background(),
		calls,
	)
	if err != nil {
		t.Fatal(err)
	}

	if len(results) != len(calls) {
		t.Fatal("unexpected result count")
	}

	for i, result := range results {
		if result.CallID != calls[i].ID {
			t.Fatal("tool result order mismatch")
		}

		if result.Name != calls[i].Function.Name {
			t.Fatal("tool result name mismatch")
		}
	}

	if results[0].IsError || results[1].IsError {
		t.Fatalf("unexpected error results: %+v", results)
	}

	var config ReadConfigOutput

	if err := json.Unmarshal(
		[]byte(results[0].Content), &config,
	); err != nil {
		t.Fatal(err)
	}

	if config.Content != "port: 8090" {
		t.Fatalf("unexpected config: %+v", config)
	}

	var logs ReadLogOutput

	if err := json.Unmarshal(
		[]byte(results[1].Content), &logs,
	); err != nil {
		t.Fatal(err)
	}

	if logs.Content != "ERROR bind failed" || logs.Lines != 1 {
		t.Fatalf("unexpected logs: %+v", logs)
	}

	if !results[2].IsError {
		t.Fatal("invalid port must be rejected")
	}
}
