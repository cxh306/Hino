package cli

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os/exec"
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
