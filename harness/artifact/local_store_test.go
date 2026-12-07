package artifact

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"
)

func testStore(t *testing.T) *LocalStore {
	t.Helper()
	s, err := NewLocalStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestLocalStoreSaveAndRead(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	text := "前缀🚀\n关键日志\n末尾"
	ref, err := s.Save(ctx, text)
	if err != nil {
		t.Fatal(err)
	}
	if ref.Bytes != int64(len(text)) || ref.Runes != utf8.RuneCountInString(text) {
		t.Fatal(ref)
	}
	info, err := os.Stat(filepath.Join(s.Root(), ref.ID))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0077 != 0 {
		t.Fatalf("artifact permissions: %v", info.Mode())
	}
	dir, err := os.Stat(s.Root())
	if err != nil {
		t.Fatal(err)
	}
	if dir.Mode().Perm()&0077 != 0 {
		t.Fatalf("directory permissions: %v", dir.Mode())
	}
	var got strings.Builder
	for offset := 0; ; {
		page, err := s.Read(ctx, ref.ID, offset, 3)
		if err != nil {
			t.Fatal(err)
		}
		if !utf8.ValidString(page.Content) {
			t.Fatal("invalid UTF-8")
		}
		if page.NextOffset != offset+utf8.RuneCountInString(page.Content) {
			t.Fatal(page)
		}
		got.WriteString(page.Content)
		if page.EOF {
			break
		}
		if page.NextOffset <= offset {
			t.Fatal("no pagination progress")
		}
		offset = page.NextOffset
	}
	if got.String() != text {
		t.Fatalf("got %q, want %q", got.String(), text)
	}
	page, err := s.Read(ctx, ref.ID, ref.Runes, 1)
	if err != nil || !page.EOF || page.Content != "" || page.NextOffset != ref.Runes {
		t.Fatalf("page=%+v err=%v", page, err)
	}
}

func TestLocalStoreExactPageEOF(t *testing.T) {
	s := testStore(t)
	ref, err := s.Save(context.Background(), "abcdef")
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		offset int
		want   string
		eof    bool
	}{{0, "abc", false}, {3, "def", true}, {6, "", true}} {
		page, err := s.Read(context.Background(), ref.ID, tt.offset, 3)
		if err != nil || page.Content != tt.want || page.EOF != tt.eof {
			t.Fatalf("page=%+v err=%v", page, err)
		}
	}
}

func TestLocalStoreInvalidInput(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	ref, err := s.Save(ctx, "中文")
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"", "../secret", "/tmp/secret", "artifact-../../x", "artifact-"} {
		if _, err := s.Read(ctx, id, 0, 1); !errors.Is(err, ErrInvalidID) {
			t.Fatalf("id=%q: %v", id, err)
		}
	}
	for _, tt := range [][2]int{{-1, 1}, {0, 0}, {0, MaxReadRunes + 1}, {3, 1}, {100, 1}} {
		if _, err := s.Read(ctx, ref.ID, tt[0], tt[1]); !errors.Is(err, ErrInvalidRange) {
			t.Fatalf("range=%v: %v", tt, err)
		}
	}
	if _, err := s.Read(ctx, "artifact-unknown", 0, 1); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if _, err := s.Save(ctx, string([]byte{0xff})); !errors.Is(err, ErrInvalidUTF8) {
		t.Fatal(err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := s.Save(canceled, "abc"); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := s.Read(canceled, ref.ID, 0, 1); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestLocalStoreRejectSymlink(t *testing.T) {
	s := testStore(t)
	outside := filepath.Join(t.TempDir(), "secret.txt")
	if err := os.WriteFile(outside, []byte("secret"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(s.Root(), "artifact-link")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if _, err := s.Read(context.Background(), "artifact-link", 0, 10); !errors.Is(err, ErrInvalidID) {
		t.Fatal(err)
	}
}

func TestLocalStoreRunIsolation(t *testing.T) {
	root := t.TempDir()
	a, err := NewLocalStore(root)
	if err != nil {
		t.Fatal(err)
	}
	b, err := NewLocalStore(root)
	if err != nil {
		t.Fatal(err)
	}
	if a.Root() == b.Root() {
		t.Fatal("shared run directory")
	}
	ref, err := a.Save(context.Background(), "private evidence")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.Read(context.Background(), ref.ID, 0, 10); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
}

func TestLocalStoreConcurrentSave(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	const n = 32
	refs := make(chan string, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ref, err := s.Save(ctx, "日志🚀")
			if err != nil {
				t.Error(err)
				return
			}
			page, err := s.Read(ctx, ref.ID, 0, 10)
			if err != nil || page.Content != "日志🚀" || !page.EOF {
				t.Errorf("page=%+v err=%v", page, err)
			}
			refs <- ref.ID
		}()
	}
	wg.Wait()
	close(refs)
	seen := map[string]bool{}
	for id := range refs {
		if seen[id] {
			t.Fatal("duplicate ID")
		}
		seen[id] = true
	}
	if len(seen) != n {
		t.Fatal("missing saves")
	}
}
