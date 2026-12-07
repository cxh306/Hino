package tool

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"hino/components/mcp"
	"hino/schema"
)

func TestMCPToolExecutor(t *testing.T) {
	var remoteCalls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID     uint64 `json:"id"`
			Method string `json:"method"`
			Params struct {
				Name      string `json:"name"`
				Arguments struct {
					Text string `json:"text"`
				} `json:"arguments"`
			} `json:"params"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		var result any
		switch req.Method {
		case "initialize":
			result = map[string]any{"protocolVersion": mcp.ProtocolVersion, "capabilities": map[string]any{"tools": map[string]any{}}, "serverInfo": map[string]string{"name": "test", "version": "1"}}
		case "notifications/initialized":
			w.WriteHeader(202)
			return
		case "tools/list":
			result = map[string]any{"tools": []any{
				map[string]any{"name": "echo", "description": "Echo text", "inputSchema": json.RawMessage(`{"type":"object","properties":{"text":{"type":"string"}},"required":["text"],"additionalProperties":false}`), "annotations": map[string]bool{"readOnlyHint": true}},
				map[string]any{"name": "not_allowed", "inputSchema": json.RawMessage(`{"type":"object"}`)},
			}}
		case "tools/call":
			remoteCalls.Add(1)
			if req.Params.Name != "echo" {
				t.Error("local prefix reached MCP server")
			}
			result = map[string]any{"content": []map[string]string{{"type": "text", "text": req.Params.Arguments.Text}}, "isError": req.Params.Arguments.Text == "fail"}
		default:
			t.Error("unexpected method")
			w.WriteHeader(400)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": result})
	}))
	defer server.Close()
	ctx := context.Background()
	client, err := mcp.Connect(ctx, server.URL+"/mcp")
	if err != nil {
		t.Fatal(err)
	}
	tools, err := DiscoverMCPTools(ctx, client, []string{"echo"})
	if err != nil || len(tools) != 1 {
		t.Fatal(tools, err)
	}
	if _, err := DiscoverMCPTools(ctx, client, []string{"missing"}); err == nil {
		t.Fatal("missing allowlisted tool accepted")
	}
	info := tools[0].Info()
	if info.Name != "mcp_echo" || info.ParallelSafe {
		t.Fatal(info)
	}
	info.Parameters[0] = 'X'
	if !json.Valid(tools[0].Info().Parameters) {
		t.Fatal("Info exposed mutable schema")
	}
	registry := NewRegistry()
	if err := registry.Register(tools[0]); err != nil {
		t.Fatal(err)
	}
	executor, err := NewExecutor(registry, ExecutorConfig{})
	if err != nil {
		t.Fatal(err)
	}
	results, err := executor.Execute(ctx, []schema.ToolCall{
		{ID: "1", Name: "mcp_echo", Arguments: `{"text":"hello"}`},
		{ID: "2", Name: "mcp_echo", Arguments: `{}`},
		{ID: "3", Name: "mcp_echo", Arguments: `{"text":"fail"}`},
		{ID: "4", Name: "mcp_not_allowed", Arguments: `{}`},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 4 || results[0].IsError || results[0].Content != "hello" || !results[1].IsError || !results[2].IsError || !strings.Contains(results[2].Content, "fail") || !results[3].IsError || remoteCalls.Load() != 2 {
		t.Fatalf("results=%+v remoteCalls=%d", results, remoteCalls.Load())
	}
}
func TestMCPRejectsExternalSchema(t *testing.T) {
	for _, raw := range []string{
		`{"type":"object","properties":{"value":{"$ref":"http://example.com/schema"}}}`,
		`{"type":"object","$id":"http://example.com/schema"}`,
		`{"type":"object","$schema":"http://example.com/dialect"}`,
	} {
		_, err := newMCPTool(nil, mcp.ToolDefinition{Name: "test", InputSchema: json.RawMessage(raw)})
		if !errors.Is(err, mcp.ErrUnsupported) {
			t.Fatalf("%s: %v", raw, err)
		}
	}
}
