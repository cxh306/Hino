package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"hino/components/mcp"
	"hino/schema"
)

func TestMCPConfig(t *testing.T) {
	base := []string{"--model", "test-model"}
	args := func(extra ...string) []string { return append(append(append([]string{}, base...), extra...), "goal") }
	c, err := ParseConfig(args())
	if err != nil || c.MCPEndpoint != "" {
		t.Fatal(c, err)
	}
	c, err = ParseConfig(args("--mcp-endpoint", "http://127.0.0.1:8765/mcp", "--mcp-tools", "lookup_hint"))
	if err != nil || c.MCPTools != "lookup_hint" {
		t.Fatal(c, err)
	}
	for _, extra := range [][]string{{"--mcp-endpoint", "http://127.0.0.1:8765/mcp"}, {"--mcp-tools", "lookup_hint"}, {"--mcp-endpoint", "http://example.com:8765/mcp", "--mcp-tools", "lookup_hint"}} {
		if _, err := ParseConfig(args(extra...)); err == nil {
			t.Fatalf("accepted %v", extra)
		}
	}
}

func TestCLIMCPToolExecution(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "test-key")
	var remoteCalls, modelCalls atomic.Int32
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID     uint64 `json:"id"`
			Method string `json:"method"`
			Params struct {
				Name      string `json:"name"`
				Arguments struct {
					Service string `json:"service"`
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
			result = map[string]any{"protocolVersion": mcp.ProtocolVersion, "capabilities": map[string]any{"tools": map[string]any{}}, "serverInfo": map[string]string{"name": "demo", "version": "1"}}
		case "notifications/initialized":
			w.WriteHeader(202)
			return
		case "tools/list":
			result = map[string]any{"tools": []any{map[string]any{"name": "lookup_hint", "description": "Lookup service hint", "inputSchema": json.RawMessage(`{"type":"object","properties":{"service":{"type":"string"}},"required":["service"]}`)}}}
		case "tools/call":
			remoteCalls.Add(1)
			if req.Params.Name != "lookup_hint" || req.Params.Arguments.Service != "server" {
				t.Errorf("wrong call: %+v", req.Params)
			}
			result = map[string]any{"content": []map[string]string{{"type": "text", "text": "recheck the configured port"}}}
		default:
			t.Error("unknown MCP method")
			w.WriteHeader(400)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": result})
	}))
	defer remote.Close()
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Inspect tool definitions in the actual model request as well as the tool-result message.
		var req struct {
			Tools []struct {
				Function struct {
					Name       string          `json:"name"`
					Parameters json.RawMessage `json:"parameters"`
				} `json:"function"`
			} `json:"tools"`
			Messages []struct {
				Role       string `json:"role"`
				ToolCallID string `json:"tool_call_id"`
				Content    string `json:"content"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		switch modelCalls.Add(1) {
		case 1:
			found := false
			for _, tool := range req.Tools {
				if tool.Function.Name == "mcp_lookup_hint" && strings.Contains(string(tool.Function.Parameters), "service") {
					found = true
				}
			}
			if !found {
				t.Error("discovered tool absent from model request")
			}
			writeCompletion(w, "", "tool_calls", []map[string]any{{"id": "call_001", "type": "function", "function": map[string]string{"name": "mcp_lookup_hint", "arguments": `{"service":"server"}`}}})
		case 2:
			found := false
			for _, m := range req.Messages {
				if m.Role == "tool" && m.ToolCallID == "call_001" && m.Content == "recheck the configured port" {
					found = true
				}
			}
			if !found {
				t.Error("MCP result absent from model history")
			}
			writeCompletion(w, "Recheck the configured port", "stop", nil)
		default:
			t.Error("unexpected model call")
			w.WriteHeader(400)
		}
	}))
	defer model.Close()
	var stdout, stderr bytes.Buffer
	err := runWithApproval(context.Background(), testCLIArgs(t, model.URL, "--mode", "react", "--mcp-endpoint", remote.URL+"/mcp", "--mcp-tools", "lookup_hint", "Get service hint"), &stdout, &stderr, func(_ context.Context, info schema.ToolInfo, call schema.ToolCall) (bool, error) {
		if info.Capability != "" || call.Name != "mcp_lookup_hint" || call.Arguments != `{"service":"server"}` {
			t.Error("unexpected approval", info, call)
			return false, nil
		}
		return true, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if modelCalls.Load() != 2 || remoteCalls.Load() != 1 || stdout.String() != "Recheck the configured port\n" {
		t.Fatalf("stdout=%q modelCalls=%d remoteCalls=%d", stdout.String(), modelCalls.Load(), remoteCalls.Load())
	}
	assertContains(t, stderr.String(), "Tool calls: 1")
}
