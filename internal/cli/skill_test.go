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

func TestSkillsCLIConfig(t *testing.T) {
	c, err := ParseConfig([]string{"--model", "demo", "goal"})
	if err != nil || c.SkillsDir != "" {
		t.Fatal(c, err)
	}
	c, err = ParseConfig([]string{"--model", "demo", "--skills-dir", "examples/skills", "goal"})
	if err != nil || c.SkillsDir != "examples/skills" {
		t.Fatal(c, err)
	}
	if _, err := ParseConfig([]string{"--model", "demo", "--skills-dir", "  ", "goal"}); err == nil {
		t.Fatal("accepted blank directory")
	}
}

func TestCLISkillActivation(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "test-key")
	root := t.TempDir()
	dir := filepath.Join(root, "service-diagnosis")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	const marker = "CHECK_CURRENT_LISTENER_789"
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("---\nname: service-diagnosis\ndescription: Diagnose service failures\n---\n"+marker+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Tools []struct {
				Function struct {
					Name        string `json:"name"`
					Description string `json:"description"`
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
		switch calls.Add(1) {
		case 1:
			found := false
			for _, x := range req.Tools {
				if x.Function.Name == "load_skill" && strings.Contains(x.Function.Description, "service-diagnosis") && strings.Contains(x.Function.Description, "Diagnose service failures") {
					found = true
				}
				if strings.Contains(x.Function.Description, marker) {
					t.Error("body leaked in description")
				}
			}
			for _, m := range req.Messages {
				if strings.Contains(m.Content, marker) {
					t.Error("body leaked before activation")
				}
			}
			if !found {
				t.Error("metadata missing")
			}
			writeCompletion(w, "", "tool_calls", []map[string]any{{"id": "call_skill", "type": "function", "function": map[string]string{"name": "load_skill", "arguments": `{"name":"service-diagnosis"}`}}})
		case 2:
			found := false
			for _, m := range req.Messages {
				if m.Role == "tool" && m.ToolCallID == "call_skill" && strings.Contains(m.Content, marker) {
					found = true
				}
			}
			if !found {
				t.Error("skill body missing after activation")
			}
			writeCompletion(w, "Use current evidence", "stop", nil)
		default:
			t.Error("unexpected model call")
			w.WriteHeader(400)
		}
	}))
	defer server.Close()
	var stdout, stderr bytes.Buffer
	err := Run(context.Background(), testCLIArgs(t, server.URL, "--mode", "react", "--skills-dir", root, "--max-tool-result-runes", "512", "Diagnose service failure"), &stdout, &stderr)
	if err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 2 || stdout.String() != "Use current evidence\n" {
		t.Fatalf("calls=%d stdout=%q", calls.Load(), stdout.String())
	}
	assertContains(t, stderr.String(), "Tool calls: 1")
}
