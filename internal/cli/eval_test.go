package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"hino/harness/evaluation"
)

// Mock only the model. Tool handlers, temporary fixtures and the evaluator are real.
func TestCLIEval(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "test-key")
	for _, guessOnly := range []bool{false, true} {
		t.Run(map[bool]string{false: "real evidence", true: "guessed answer"}[guessOnly], func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				request, ok := readChatRequest(t, w, r)
				if !ok {
					return
				}
				var goal string
				toolResults := 0
				for _, m := range request.Messages {
					switch m.Role {
					case "user":
						goal = m.Content
					case "tool":
						toolResults++
					}
				}
				for _, c := range evaluation.Cases() {
					if goal != c.Goal {
						continue
					}
					if guessOnly || toolResults > 0 {
						writeCompletion(w, c.Expected, "stop", nil)
						return
					}
					calls := []map[string]any{}
					if c.NeedConfig {
						calls = append(calls, map[string]any{"id": "cfg", "type": "function", "function": map[string]string{"name": "read_config", "arguments": `{"path":"eval-service.json"}`}})
					}
					if c.NeedLog {
						calls = append(calls, map[string]any{"id": "log", "type": "function", "function": map[string]string{"name": "read_log", "arguments": `{"path":"eval-service.log","lines":2}`}})
					}
					writeCompletion(w, "", "tool_calls", calls)
					return
				}
				t.Errorf("unknown evaluation goal %q", goal)
				w.WriteHeader(400)
			}))
			defer server.Close()
			var stdout, stderr bytes.Buffer
			err := Run(context.Background(), []string{"eval", "--provider", "openai", "--model", "test-model", "--base-url", server.URL + "/v1", "--timeout", "5s"}, &stdout, &stderr)
			var report evaluation.Report
			if decodeErr := json.Unmarshal(stdout.Bytes(), &report); decodeErr != nil {
				t.Fatalf("decode %v stdout=%s err=%v", decodeErr, stdout.String(), err)
			}
			if report.Executed != 3 || report.Planned != 3 {
				t.Fatal(report)
			}
			if guessOnly {
				if err == nil || report.Passed != 0 {
					t.Fatal(report, err)
				}
			} else {
				if err != nil || report.Passed != 3 {
					t.Fatal(report, err)
				}
			}
		})
	}
}

func TestCLIEvalInvalidArguments(t *testing.T) {
	for _, args := range [][]string{{"eval", "--model", "test", "--repeat", "0"}, {"eval", "--model", "test", "arbitrary prompt"}, {"eval", "--model", "test", "--mode", "invalid"}} {
		var out, stderr bytes.Buffer
		if err := Run(context.Background(), args, &out, &stderr); err == nil {
			t.Fatal("invalid arguments accepted", args)
		}
	}
}
