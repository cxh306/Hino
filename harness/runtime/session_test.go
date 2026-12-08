package runtime

import (
	"errors"
	"sync"
	"testing"

	"hino/schema"
)

func TestSessionCommitAndSnapshot(t *testing.T) {
	var session Session
	history, err := session.begin()
	if err != nil || len(history) != 0 {
		t.Fatalf("begin: %v, %v", history, err)
	}
	if _, err := session.begin(); !errors.Is(err, ErrSessionBusy) {
		t.Fatalf("busy: %v", err)
	}
	session.complete("first", "answer", true)
	history = session.History()
	if len(history) != 2 || history[0].Role != schema.RoleUser || history[1].Role != schema.RoleAssistant {
		t.Fatalf("history: %+v", history)
	}
	history[0].Content = "modified snapshot"
	history, err = session.begin()
	if err != nil || len(history) != 2 || history[0].Content != "first" {
		t.Fatalf("snapshot: %+v, %v", history, err)
	}
	session.complete("failed", "partial", false)
	if got := session.History(); len(got) != 2 || got[1].Content != "answer" {
		t.Fatalf("failed turn changed history: %+v", got)
	}
}

func TestSessionConcurrentBegin(t *testing.T) {
	session := NewSession()
	const n = 16
	outcomes := make(chan error, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); _, err := session.begin(); outcomes <- err }()
	}
	wg.Wait()
	close(outcomes)
	successes := 0
	for err := range outcomes {
		if err == nil {
			successes++
		} else if !errors.Is(err, ErrSessionBusy) {
			t.Fatal(err)
		}
	}
	if successes != 1 {
		t.Fatalf("active runs = %d", successes)
	}
	session.complete("hello", "world", true)
	if _, err := session.begin(); err != nil {
		t.Fatal(err)
	}
	session.complete("", "", false)
	var missing *Session
	if _, err := missing.begin(); !errors.Is(err, ErrInvalidSession) {
		t.Fatalf("nil session: %v", err)
	}
}
