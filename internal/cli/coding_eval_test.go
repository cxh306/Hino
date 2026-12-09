package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"

	ceval "hino/applications/coding/evaluation"
)

// Only the model is mocked. The real registry, permission policy, workspace,
// tools, Coding Service and evaluator execute, including the real Go command.
func TestCLICodingEval(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("Go unavailable")
	}
	t.Setenv("OPENAI_API_KEY", "test-key")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		request, ok := readChatRequest(t, w, r)
		if !ok {
			return
		}
		var goal string
		toolCount := 0
		for _, m := range request.Messages {
			switch m.Role {
			case "user":
				goal = m.Content
			case "tool":
				toolCount++
			}
		}
		call := func(name string, args map[string]any) {
			data, err := json.Marshal(args)
			if err != nil {
				t.Error(err)
				w.WriteHeader(500)
				return
			}
			writeCompletion(w, "", "tool_calls", []map[string]any{{"id": name + string(rune('a'+toolCount)), "type": "function", "function": map[string]string{"name": name, "arguments": string(data)}}})
		}
		switch {
		case strings.HasPrefix(goal, "Find RequestLimit"):
			switch toolCount {
			case 0:
				call("search_code", map[string]any{"query": "RequestLimit"})
			case 1:
				call("read_file", map[string]any{"path": "settings.go"})
			default:
				writeCompletion(w, "73", "stop", nil)
			}
		case strings.HasPrefix(goal, "Create flags.go"):
			if toolCount == 0 {
				call("write_file", map[string]any{"path": "flags.go", "content": "package demo\n\nconst Enabled = true\n"})
			} else {
				writeCompletion(w, "created", "stop", nil)
			}
		case strings.Contains(goal, "implementation of Add"):
			switch toolCount {
			case 0, 3:
				call("run_command", map[string]any{"command": "go test ./..."})
			case 1:
				call("read_file", map[string]any{"path": "calculator.go"})
			case 2:
				call("edit_file", map[string]any{"path": "calculator.go", "old_string": "return a - b", "new_string": "return a + b"})
			default:
				writeCompletion(w, "done", "stop", nil)
			}
		default:
			t.Errorf("unknown goal: %q", goal)
			w.WriteHeader(400)
		}
	}))
	defer server.Close()
	var out, stderr bytes.Buffer
	err := Run(context.Background(), []string{"eval", "--suite", "coding", "--provider", "openai", "--model", "test-model", "--base-url", server.URL + "/v1", "--enable-go-test", "--parallel", "2", "--timeout", "5m"}, &out, &stderr)
	var report ceval.Report
	if decodeErr := json.Unmarshal(out.Bytes(), &report); decodeErr != nil {
		t.Fatalf("decode %v err=%v output=%s", decodeErr, err, out.String())
	}
	if err != nil || report.Planned != 3 || report.Executed != 3 || report.Passed != 3 {
		t.Fatalf("report=%+v err=%v stderr=%s", report, err, stderr.String())
	}
}

func TestCLICodingEvalRejectsInvalidOptions(t *testing.T) {
	for _, args := range [][]string{{"--suite", "unknown"}, {"--suite", "coding"}, {"--suite", "coding", "--enable-go-test", "--mode", "dag"}, {"--suite", "coding", "--enable-go-test", "--parallel", "5"}, {"--suite", "diagnostic", "--enable-go-test"}} {
		var out, stderr bytes.Buffer
		if err := Run(context.Background(), append([]string{"eval", "--model", "test-model"}, args...), &out, &stderr); err == nil {
			t.Fatal("invalid options accepted", args)
		}
	}
}
