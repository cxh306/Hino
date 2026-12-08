package cli

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestChatConfig(t *testing.T) {
	if _, err := parseConfigFor([]string{"--model", "test"}, &bytes.Buffer{}, true); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"--model", "test", "prompt"}, {"--model", "test", "--mode", "dag"}} {
		if _, err := parseConfigFor(args, &bytes.Buffer{}, true); err == nil {
			t.Fatalf("accepted %v", args)
		}
	}
	if _, err := ParseConfig([]string{"--model", "test"}); err == nil {
		t.Fatal("run without prompt accepted")
	}
}

func TestCLIChat(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "test-key")
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req, ok := readChatRequest(t, w, r)
		if !ok {
			return
		}
		switch n := calls.Add(1); n {
		case 1:
			if len(req.Messages) != 2 || req.Messages[1].Content != "hello" {
				t.Errorf("first: %+v", req.Messages)
			}
			writeCompletion(w, "first answer", "stop", nil)
		case 2:
			if len(req.Messages) != 4 || req.Messages[1].Content != "hello" || req.Messages[2].Content != "first answer" || req.Messages[3].Content != "follow up" {
				t.Errorf("second: %+v", req.Messages)
			}
			writeCompletion(w, "second answer", "stop", nil)
		default:
			t.Errorf("unexpected request %d", n)
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer server.Close()
	var out, stderr bytes.Buffer
	args := testCLIArgs(t, server.URL)[1:]
	if err := runChat(context.Background(), args, strings.NewReader("hello\n\nfollow up\n/exit\nignored\n"), &out, &stderr, nil); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 2 || out.String() != "first answer\nsecond answer\n" {
		t.Fatalf("calls=%d stdout=%q stderr=%q", calls.Load(), out.String(), stderr.String())
	}
}
