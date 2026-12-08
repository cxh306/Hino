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

func TestCLIChatResume(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "test-key")
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req, ok := readChatRequest(t, w, r)
		if !ok {
			return
		}
		switch calls.Add(1) {
		case 1:
			if len(req.Messages) != 2 || req.Messages[1].Content != "hello" {
				t.Errorf("first: %+v", req.Messages)
			}
			writeCompletion(w, "first answer", "stop", nil)
		case 2:
			if len(req.Messages) != 4 || req.Messages[1].Content != "hello" || req.Messages[2].Content != "first answer" || req.Messages[3].Content != "follow up" {
				t.Errorf("restored: %+v", req.Messages)
			}
			writeCompletion(w, "second answer", "stop", nil)
		default:
			t.Error("unexpected model request")
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer server.Close()
	args := append(testCLIArgs(t, server.URL)[1:], "--session-file", filepath.Join(t.TempDir(), "chat.json"))
	var out, stderr bytes.Buffer
	for _, input := range []string{"hello\n/exit\n", "follow up\n/exit\n"} {
		if err := runChat(context.Background(), args, strings.NewReader(input), &out, &stderr, nil); err != nil {
			t.Fatal(err)
		}
	}
	if calls.Load() != 2 || out.String() != "first answer\nsecond answer\n" {
		t.Fatalf("calls=%d output=%q stderr=%q", calls.Load(), out.String(), stderr.String())
	}
}

func TestSessionFileConfig(t *testing.T) {
	c, err := parseConfigFor([]string{"--model", "test", "--session-file", "chat.json"}, &bytes.Buffer{}, true)
	if err != nil || c.SessionFile != "chat.json" {
		t.Fatalf("config: %+v %v", c, err)
	}
	if _, err := ParseConfig([]string{"--model", "test", "--session-file", "chat.json", "prompt"}); err == nil {
		t.Fatal("run accepted chat-only flag")
	}
	if _, err := parseConfigFor([]string{"--model", "test", "--session-file", "  "}, &bytes.Buffer{}, true); err == nil {
		t.Fatal("blank path accepted")
	}
}
