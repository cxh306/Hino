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
)

func TestPermissionCLIConfig(t *testing.T) {
	for _, args := range [][]string{
		{"--tool-policy", "bogus"}, {"--allow-tools", "read_log"}, {"--tool-policy", "allowlist", "--allow-tools", "*"},
	} {
		if _, err := ParseConfig(append(append([]string{"--model", "demo"}, args...), "goal")); err == nil {
			t.Fatal("accepted", args)
		}
	}
	c, err := ParseConfig([]string{"--model", "demo", "--tool-policy", "allowlist", "--allow-tools", "read_log", "goal"})
	if err != nil || c.ToolPolicy != "allowlist" || c.AllowTools != "read_log" {
		t.Fatal(c, err)
	}
}

func TestCLIPermissionDenied(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "test-key")
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Tools []struct {
				Function struct {
					Name string `json:"name"`
				} `json:"function"`
			} `json:"tools"`
			Messages []struct {
				Role       string `json:"role"`
				Content    string `json:"content"`
				ToolCallID string `json:"tool_call_id"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		if len(req.Tools) != 1 || req.Tools[0].Function.Name != "read_log" {
			t.Error("wrong advertised tools", req.Tools)
		}
		switch calls.Add(1) {
		case 1:
			writeCompletion(w, "", "tool_calls", []map[string]any{{"id": "forged", "type": "function", "function": map[string]string{"name": "read_config", "arguments": `{}`}}})
		case 2:
			found := false
			for _, m := range req.Messages {
				if m.Role == "tool" && m.ToolCallID == "forged" && strings.Contains(m.Content, "tool permission denied") {
					found = true
				}
			}
			if !found {
				t.Error("missing permission denial feedback")
			}
			writeCompletion(w, "Permission prevented the check", "stop", nil)
		default:
			t.Error("unexpected call")
			w.WriteHeader(400)
		}
	}))
	defer srv.Close()
	var stdout, stderr bytes.Buffer
	err := Run(context.Background(), testCLIArgs(t, srv.URL, "--mode", "react", "--tool-policy", "allowlist", "--allow-tools", "read_log", "diagnose"), &stdout, &stderr)
	if err != nil || calls.Load() != 2 || stdout.String() != "Permission prevented the check\n" {
		t.Fatal(err, calls.Load(), stdout.String(), stderr.String())
	}
	assertContains(t, stderr.String(), "Tool calls: 1")
}
