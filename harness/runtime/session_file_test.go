package runtime

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"hino/schema"
)

func TestSessionFileRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sessions", "chat.json")
	f, err := OpenSessionFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s, err := f.Load()
	if err != nil || len(s.History()) != 0 {
		t.Fatalf("load new: %v", err)
	}
	if _, err := OpenSessionFile(path); !errors.Is(err, ErrSessionFileBusy) {
		t.Fatalf("lock: %v", err)
	}
	s.complete("检查端口", "8080", true)
	s.complete("failed", "partial", false)
	if err := f.Save(s); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	f, err = OpenSessionFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	restored, err := f.Load()
	if err != nil {
		t.Fatal(err)
	}
	h := restored.History()
	if len(h) != 2 || h[0].Role != schema.RoleUser || h[0].Content != "检查端口" || h[1].Role != schema.RoleAssistant || h[1].Content != "8080" {
		t.Fatalf("history: %+v", h)
	}
	restored.complete("follow-up", "answer", true)
	if err := f.Save(restored); err != nil {
		t.Fatal(err)
	}
	if s2, err := f.Load(); err != nil || len(s2.History()) != 4 {
		t.Fatalf("second load: %v", err)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm()&0077 != 0 {
		t.Fatalf("file permissions: %v", err)
	}
}

func TestSessionFileInvalid(t *testing.T) {
	for _, data := range []string{`{}`, `{"version":2,"turns":[]}`, `{"version":1,"turns":null}`, `{"version":1,"turns":[{"user":"","assistant":"a"}]}`, `{"version":1,"turns":[]} {}`, `{"version":1,"turns":[],"budget":1}`, strings.Repeat("x", MaxSessionFileBytes+1)} {
		path := filepath.Join(t.TempDir(), "chat.json")
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		f, err := OpenSessionFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Load(); err == nil {
			t.Errorf("accepted invalid session of %d bytes", len(data))
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSessionFileSaveFailureKeepsPrevious(t *testing.T) {
	path := filepath.Join(t.TempDir(), "chat.json")
	f, err := OpenSessionFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	s := NewSession()
	s.complete("first", "answer", true)
	if err := f.Save(s); err != nil {
		t.Fatal(err)
	}
	s.complete("second", strings.Repeat("x", MaxSessionFileBytes), true)
	if err := f.Save(s); err == nil {
		t.Fatal("oversized save accepted")
	}
	loaded, err := f.Load()
	if err != nil || len(loaded.History()) != 2 {
		t.Fatalf("previous snapshot lost: %v", err)
	}
}

func TestSessionFileRejectsSymlink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	if err := os.WriteFile(target, []byte("unchanged"), 0600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "chat.json")
	if err := os.Symlink(target, path); err != nil {
		t.Skip(err)
	}
	f, err := OpenSessionFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.Load(); err == nil {
		t.Fatal("symlink loaded")
	}
	if err := f.Save(NewSession()); err == nil {
		t.Fatal("symlink overwritten")
	}
	if raw, err := os.ReadFile(target); err != nil || string(raw) != "unchanged" {
		t.Fatal("target changed")
	}
}
