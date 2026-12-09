package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestCLIWorkspaceSearchAndRead(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "test-key")
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\n// evidence\n"), 0600); err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Messages []struct {
				Role, Content string
				ToolCallID    string `json:"tool_call_id"`
			}
			Tools []struct{ Function struct{ Name string } }
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		if len(request.Tools) != 2 || request.Tools[0].Function.Name != "read_file" || request.Tools[1].Function.Name != "search_code" {
			t.Errorf("unexpected tool list: %+v", request.Tools)
		}
		switch calls.Add(1) {
		case 1:
			if len(request.Messages) == 0 || !strings.Contains(request.Messages[0].Content, "Inspect source code") {
				t.Error("missing workspace prompt")
			}
			writeCompletion(w, "", "tool_calls", []map[string]any{{"id": "search1", "type": "function", "function": map[string]any{"name": "search_code", "arguments": `{"query":"evidence"}`}}})
		case 2:
			var located bool
			for _, message := range request.Messages {
				if message.Role == "tool" && message.ToolCallID == "search1" && strings.Contains(message.Content, `"path":"main.go"`) && strings.Contains(message.Content, `"line":2`) {
					located = true
				}
			}
			if !located {
				t.Error("missing search evidence")
			}
			writeCompletion(w, "", "tool_calls", []map[string]any{{"id": "read1", "type": "function", "function": map[string]any{"name": "read_file", "arguments": `{"path":"main.go","start_line":2,"end_line":2}`}}})
		case 3:
			var found bool
			for _, message := range request.Messages {
				if message.Role == "tool" && message.ToolCallID == "read1" && strings.Contains(message.Content, "// evidence") && !strings.Contains(message.Content, "package main") {
					found = true
				}
			}
			if !found {
				t.Error("missing targeted source evidence")
			}
			writeCompletion(w, "source verified", "stop", nil)
		default:
			t.Error("unexpected extra model call")
			w.WriteHeader(500)
		}
	}))
	defer server.Close()
	var stdout, stderr bytes.Buffer
	err := Run(context.Background(), testCLIArgs(t, server.URL, "--workspace", root, "--permission-mode", "readonly", "locate the evidence comment and read its line"), &stdout, &stderr)
	if err != nil || calls.Load() != 3 || !strings.Contains(stdout.String(), "source verified") {
		t.Fatalf("calls=%d stdout=%q stderr=%q err=%v", calls.Load(), stdout.String(), stderr.String(), err)
	}
}

func TestWorkspaceConfigRestrictions(t *testing.T) {
	for _, flags := range [][]string{{"--workspace", " "}, {"--workspace", ".", "--checkpoint-file", "checkpoint.json"}, {"--workspace", ".", "--mcp-endpoint", "http://127.0.0.1:9999", "--mcp-tools", "example"}} {
		args := append([]string{"--model", "test"}, flags...)
		args = append(args, "inspect")
		if _, err := ParseConfig(args); err == nil {
			t.Fatalf("accepted %v", args)
		}
	}
}
