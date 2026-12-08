package cli

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestCheckpointConfig(t *testing.T) {
	good := []string{"--model", "test", "--checkpoint-file", "run.json", "--resume"}
	if c, err := ParseConfig(good); err != nil || !c.Resume {
		t.Fatalf("resume: %+v %v", c, err)
	}
	for _, args := range [][]string{
		{"--resume"}, {"--pause-after-turns", "1", "goal"}, {"--checkpoint-file", "run.json", "--resume", "goal"},
		{"--checkpoint-file", "run.json", "--stream", "goal"}, {"--checkpoint-file", "run.json", "--mode", "dag", "goal"},
		{"--checkpoint-file", "run.json", "--artifact-root", "artifacts", "--max-tool-result-runes", "1024", "goal"}, {"--checkpoint-file", "run.json", "--pause-after-turns", "-1", "goal"},
	} {
		if _, err := ParseConfig(append([]string{"--model", "test"}, args...)); err == nil {
			t.Errorf("accepted %v", args)
		}
	}
}

func TestCLICheckpointResume(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "test-key")
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req, ok := readChatRequest(t, w, r)
		if !ok {
			return
		}
		switch calls.Add(1) {
		case 1:
			writeCompletion(w, "", "tool_calls", []map[string]any{{"id": "call-1", "type": "function", "function": map[string]any{"name": "read_config", "arguments": `{"path":"missing.json"}`}}})
		case 2:
			if len(req.Messages) != 4 || req.Messages[3].Role != "tool" || req.Messages[3].ToolCallID != "call-1" {
				t.Errorf("resumed history: %+v", req.Messages)
			}
			writeCompletion(w, "config not found", "stop", nil)
		default:
			t.Error("unexpected extra model request")
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer server.Close()
	path := filepath.Join(t.TempDir(), "run.json")
	args := testCLIArgs(t, server.URL, "--checkpoint-file", path)
	var out, stderr bytes.Buffer
	if err := runWithApproval(context.Background(), append(append([]string{}, args...), "--pause-after-turns", "1", "check config"), &out, &stderr, nil); err != nil {
		t.Fatal(err)
	}
	if out.Len() != 0 || !strings.Contains(stderr.String(), "Status: paused") {
		t.Fatalf("pause: stdout=%q stderr=%q", out.String(), stderr.String())
	}
	stderr.Reset()
	if err := runWithApproval(context.Background(), append(append([]string{}, args...), "--resume"), &out, &stderr, nil); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 2 || out.String() != "config not found\n" || !strings.Contains(stderr.String(), "Model calls: 2") || !strings.Contains(stderr.String(), "Tool calls: 1") {
		t.Fatalf("resume: calls=%d stdout=%q stderr=%q", calls.Load(), out.String(), stderr.String())
	}
}
