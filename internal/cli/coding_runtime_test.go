package cli

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"hino/applications/coding"
)

func TestCLIRequireGoTest(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("Go unavailable")
	}
	t.Setenv("OPENAI_API_KEY", "test-key")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := readChatRequest(t, w, r); !ok {
			return
		}
		writeCompletion(w, "tests passed", "stop", nil)
	}))
	defer server.Close()
	var stdout, stderr bytes.Buffer
	err := Run(context.Background(), testCLIArgs(t, server.URL, "--workspace", t.TempDir(), "--permission-mode", "auto", "--enable-go-test", "--require-go-test", "run tests"), &stdout, &stderr)
	if !errors.Is(err, coding.ErrVerificationRequired) || !strings.Contains(stderr.String(), "Status: succeeded") || !strings.Contains(stderr.String(), "Task outcome: not_achieved") || !strings.Contains(stderr.String(), "Go test evidence: missing") || !strings.Contains(stdout.String(), "tests passed") {
		t.Fatalf("stdout=%q stderr=%q err=%v", stdout.String(), stderr.String(), err)
	}
}

func TestCLIRequireGoTestWithOffloadedOutput(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "test-key")
	workspace := t.TempDir()
	// Long package paths make successful Go test output exceed 512 runes.
	module := "module example.com/" + strings.Repeat("a", 180) + "\n\ngo 1.23\n"
	if err := os.WriteFile(filepath.Join(workspace, "go.mod"), []byte(module), 0600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"one", "two", "three"} {
		dir := filepath.Join(workspace, name)
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
		source := "package " + name + "\n\nimport \"testing\"\n\nfunc TestFixture(t *testing.T) {}\n"
		if err := os.WriteFile(filepath.Join(dir, "source_test.go"), []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		request, ok := readChatRequest(t, w, r)
		if !ok {
			return
		}
		for _, message := range request.Messages {
			if message.Role == "tool" {
				if !strings.Contains(message.Content, "[TOOL RESULT OFFLOADED]") {
					t.Errorf("expected an artifact preview, got %q", message.Content)
				}
				writeCompletion(w, "verified", "stop", nil)
				return
			}
		}
		writeCompletion(w, "", "tool_calls", []map[string]any{{
			"id":   "test-command",
			"type": "function",
			"function": map[string]string{
				"name":      "run_command",
				"arguments": `{"command":"go test ./..."}`,
			},
		}})
	}))
	defer server.Close()

	var stdout, stderr bytes.Buffer
	args := testCLIArgs(t, server.URL, "--workspace", workspace, "--permission-mode", "auto",
		"--enable-go-test", "--require-go-test", "--artifact-root", t.TempDir(),
		"--max-tool-result-runes", "512", "--timeout", "30s", "run tests")
	err := Run(context.Background(), args, &stdout, &stderr)
	if err != nil || strings.TrimSpace(stdout.String()) != "verified" ||
		!strings.Contains(stderr.String(), "Go test evidence: passed") {
		t.Fatalf("stdout=%q stderr=%q err=%v", stdout.String(), stderr.String(), err)
	}
}

func TestCLIRequireGoTestConfig(t *testing.T) {
	for _, args := range [][]string{
		{"--require-go-test", "goal"},
		{"--workspace", ".", "--require-go-test", "goal"},
		{"--workspace", ".", "--enable-go-test", "--require-go-test", "--permission-mode", "readonly", "goal"},
		{"--workspace", ".", "--enable-go-test", "--require-go-test", "--mode", "dag", "goal"},
	} {
		args = append([]string{"--model", "test"}, args...)
		if _, err := ParseConfig(args); err == nil {
			t.Errorf("unexpected success: %v", args)
		}
	}
}
