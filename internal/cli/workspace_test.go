package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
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
	for _, flags := range [][]string{{"--enable-go-test"}, {"--workspace", " "}, {"--workspace", ".", "--checkpoint-file", "checkpoint.json"}, {"--workspace", ".", "--mcp-endpoint", "http://127.0.0.1:9999", "--mcp-tools", "example"}} {
		args := append([]string{"--model", "test"}, flags...)
		args = append(args, "inspect")
		if _, err := ParseConfig(args); err == nil {
			t.Fatalf("accepted %v", args)
		}
	}
}

func TestCLIWorkspaceEditRepair(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "test-key")
	root := t.TempDir()
	path := filepath.Join(root, "main.go")
	if err := os.WriteFile(path, []byte("package main\n// old\n"), 0600); err != nil {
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
		if len(request.Tools) != 4 || request.Tools[0].Function.Name != "edit_file" || request.Tools[1].Function.Name != "read_file" || request.Tools[2].Function.Name != "search_code" || request.Tools[3].Function.Name != "write_file" {
			t.Errorf("unexpected tools %+v", request.Tools)
		}
		hasResult := func(id, content string) bool {
			for _, msg := range request.Messages {
				if msg.Role == "tool" && msg.ToolCallID == id && strings.Contains(msg.Content, content) {
					return true
				}
			}
			return false
		}
		call := func(id, name, args string) {
			writeCompletion(w, "", "tool_calls", []map[string]any{{"id": id, "type": "function", "function": map[string]any{"name": name, "arguments": args}}})
		}
		switch calls.Add(1) {
		case 1:
			call("r1", "read_file", `{"path":"main.go"}`)
		case 2:
			if !hasResult("r1", "// old") {
				t.Error("missing initial source")
			}
			call("e1", "edit_file", `{"path":"main.go","old_string":"// wrong","new_string":"// new"}`)
		case 3:
			if !hasResult("e1", "old_string not found") {
				t.Error("missing recoverable error")
			}
			call("r2", "read_file", `{"path":"main.go"}`)
		case 4:
			if !hasResult("r2", "// old") {
				t.Error("missing refreshed source")
			}
			call("e2", "edit_file", `{"path":"main.go","old_string":"// old","new_string":"// new"}`)
		case 5:
			if !hasResult("e2", `"replacements":1`) {
				t.Error("missing edit success")
			}
			call("r3", "read_file", `{"path":"main.go"}`)
		case 6:
			if !hasResult("r3", "// new") {
				t.Error("missing verified source")
			}
			writeCompletion(w, "edit verified", "stop", nil)
		default:
			t.Error("unexpected model call")
			w.WriteHeader(500)
		}
	}))
	defer server.Close()
	var stdout, stderr bytes.Buffer
	err := Run(context.Background(), testCLIArgs(t, server.URL, "--workspace", root, "--permission-mode", "auto", "--max-model-calls", "10", "--max-tool-calls", "10", "change the comment"), &stdout, &stderr)
	if err != nil || calls.Load() != 6 || !strings.Contains(stdout.String(), "edit verified") {
		t.Fatalf("calls=%d stdout=%q stderr=%q err=%v", calls.Load(), stdout.String(), stderr.String(), err)
	}
	b, err := os.ReadFile(path)
	if err != nil || string(b) != "package main\n// new\n" {
		t.Fatalf("%q %v", b, err)
	}
}

func TestCLIWorkspaceWriteAndVerify(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "test-key")
	root := t.TempDir()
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
		if len(request.Tools) != 4 || request.Tools[3].Function.Name != "write_file" {
			t.Errorf("unexpected tools %+v", request.Tools)
		}
		hasResult := func(id, content string) bool {
			for _, m := range request.Messages {
				if m.Role == "tool" && m.ToolCallID == id && strings.Contains(m.Content, content) {
					return true
				}
			}
			return false
		}
		call := func(id, name, args string) {
			writeCompletion(w, "", "tool_calls", []map[string]any{{"id": id, "type": "function", "function": map[string]any{"name": name, "arguments": args}}})
		}
		switch calls.Add(1) {
		case 1:
			call("w1", "write_file", `{"path":"new.go","content":"package demo\n"}`)
		case 2:
			if !hasResult("w1", `"created":true`) {
				t.Error("missing creation result")
			}
			call("r1", "read_file", `{"path":"new.go"}`)
		case 3:
			if !hasResult("r1", "package demo") {
				t.Error("missing readback")
			}
			writeCompletion(w, "creation verified", "stop", nil)
		default:
			t.Error("unexpected extra call")
			w.WriteHeader(500)
		}
	}))
	defer server.Close()
	var stdout, stderr bytes.Buffer
	err := Run(context.Background(), testCLIArgs(t, server.URL, "--workspace", root, "--permission-mode", "auto", "create new.go"), &stdout, &stderr)
	if err != nil || calls.Load() != 3 || !strings.Contains(stdout.String(), "creation verified") {
		t.Fatalf("calls=%d stdout=%q stderr=%q err=%v", calls.Load(), stdout.String(), stderr.String(), err)
	}
	b, err := os.ReadFile(filepath.Join(root, "new.go"))
	if err != nil || string(b) != "package demo\n" {
		t.Fatalf("%q %v", b, err)
	}
}

func TestCLIWorkspaceRunCommand(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("Go unavailable")
	}
	t.Setenv("OPENAI_API_KEY", "test-key")
	for _, tc := range []struct {
		name, mode      string
		enable, visible bool
	}{
		{"default disabled", "auto", false, false},
		{"readonly", "readonly", true, false},
		{"enabled", "auto", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			// An isolated, deliberately invalid package must produce a normal nonzero exit.
			if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module demo\n\ngo 1.20\n"), 0600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, "broken.go"), []byte("package demo\nfunc broken(\n"), 0600); err != nil {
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
				visible := false
				for _, info := range request.Tools {
					if info.Function.Name == "run_command" {
						visible = true
					}
				}
				if visible != tc.visible {
					t.Errorf("run_command visibility = %v want %v", visible, tc.visible)
				}
				switch calls.Add(1) {
				case 1:
					if !tc.visible {
						writeCompletion(w, "command unavailable", "stop", nil)
						return
					}
					writeCompletion(w, "", "tool_calls", []map[string]any{{"id": "cmd1", "type": "function", "function": map[string]any{"name": "run_command", "arguments": `{"command":"go test ./..."}`}}})
				case 2:
					found := false
					for _, m := range request.Messages {
						if m.Role == "tool" && m.ToolCallID == "cmd1" && strings.Contains(m.Content, `"passed":false`) && strings.Contains(m.Content, `"exit_code":1`) {
							found = true
						}
					}
					if !found {
						t.Error("missing normal nonzero command result")
					}
					writeCompletion(w, "tests failed", "stop", nil)
				default:
					t.Error("unexpected model invocation")
					w.WriteHeader(500)
				}
			}))
			defer server.Close()
			args := []string{"--workspace", root, "--permission-mode", tc.mode, "--timeout", "30s"}
			if tc.enable {
				args = append(args, "--enable-go-test")
			}
			args = append(args, "run tests")
			var stdout, stderr bytes.Buffer
			err := Run(context.Background(), testCLIArgs(t, server.URL, args...), &stdout, &stderr)
			wantCalls, wantText := int32(1), "command unavailable"
			if tc.visible {
				wantCalls, wantText = 2, "tests failed"
			}
			if err != nil || calls.Load() != wantCalls || !strings.Contains(stdout.String(), wantText) {
				t.Fatalf("calls=%d stdout=%q stderr=%q err=%v", calls.Load(), stdout.String(), stderr.String(), err)
			}
		})
	}
}
