package memory

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func mustStore(t *testing.T, root string) *LocalStore {
	t.Helper()
	s, err := NewLocalStore(root)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestMemoryPersistenceAndScope(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	a := mustStore(t, filepath.Join(root, "project-a"))
	b := mustStore(t, filepath.Join(root, "project-b"))
	if err := a.Put(ctx, Note{Key: " SERVER.JSON ", Content: "端口配置不代表实时占用"}); err != nil {
		t.Fatal(err)
	}
	reopened := mustStore(t, filepath.Join(root, "project-a"))
	got, err := reopened.Search(ctx, "读取 Server.JSON")
	if err != nil || len(got) != 1 || got[0].Key != "server.json" || got[0].Content != "端口配置不代表实时占用" {
		t.Fatalf("got=%+v err=%v", got, err)
	}
	if got, err := b.Search(ctx, "server.json"); err != nil || len(got) != 0 {
		t.Fatalf("cross-scope leak: %+v, %v", got, err)
	}
	if got, err := reopened.Search(ctx, "读取日志"); err != nil || len(got) != 0 {
		t.Fatalf("irrelevant memory: %+v, %v", got, err)
	}
	if err := reopened.Put(ctx, Note{Key: "Server.json", Content: "updated"}); err != nil {
		t.Fatal(err)
	}
	got, err = a.Search(ctx, "server.json")
	if err != nil || len(got) != 1 || got[0].Content != "updated" {
		t.Fatalf("update: %+v, %v", got, err)
	}
	if err := reopened.Delete(ctx, "server.json"); err != nil {
		t.Fatal(err)
	}
	if err := reopened.Delete(ctx, "SERVER.JSON"); err != nil {
		t.Fatal(err)
	}
	if got, err := a.Search(ctx, "server.json"); err != nil || len(got) != 0 {
		t.Fatalf("deleted note: %+v, %v", got, err)
	}
}

func TestMemorySearchRankingAndLimit(t *testing.T) {
	ctx := context.Background()
	s := mustStore(t, t.TempDir())
	for _, k := range []string{"server", "json", "server.json", "端口", "服务端口", "unrelated"} {
		if err := s.Put(ctx, Note{Key: k, Content: k}); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.Search(ctx, "读取 SERVER.JSON 并检查服务端口")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"server.json", "server", "json"}
	if len(got) != MaxRetrieved {
		t.Fatalf("got %d notes", len(got))
	}
	for i, key := range want {
		if got[i].Key != key {
			t.Fatalf("got %+v", got)
		}
	}
	got, err = s.Search(ctx, "服务端口")
	if err != nil || len(got) != 2 || got[0].Key != "服务端口" {
		t.Fatalf("Unicode match: %+v, %v", got, err)
	}
}

func TestMemoryInvalidAndCanceled(t *testing.T) {
	ctx := context.Background()
	s := mustStore(t, t.TempDir())
	for _, note := range []Note{
		{Key: "", Content: "note"}, {Key: "key", Content: " "},
		{Key: strings.Repeat("键", MaxKeyRunes+1), Content: "note"},
		{Key: "key", Content: strings.Repeat("中", MaxNoteRunes+1)},
		{Key: string([]byte{0xff}), Content: "note"},
	} {
		if err := s.Put(ctx, note); !errors.Is(err, ErrInvalidNote) {
			t.Fatalf("invalid note accepted: %v", err)
		}
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if err := s.Put(canceled, Note{Key: "k", Content: "note"}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := s.Search(canceled, "k"); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if err := s.Delete(canceled, "k"); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestMemoryPathAndCorruptFile(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	s := mustStore(t, filepath.Join(root, "memory"))
	if err := s.Put(ctx, Note{Key: "../../secret", Content: "note"}); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(s.root)
	if err != nil || len(entries) != 1 || entries[0].Name() != noteFilename("../../secret") {
		t.Fatalf("unsafe path: %+v %v", entries, err)
	}
	if err := s.Delete(ctx, "../../secret"); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(root, "outside")
	if err := os.WriteFile(outside, []byte(`{"key":"secret","content":"outside"}`), 0600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(s.root, noteFilename("secret"))
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if _, err := s.Search(ctx, "secret"); !errors.Is(err, ErrCorruptNote) {
		t.Fatalf("symlink accepted: %v", err)
	}
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(link, []byte(`{"key":"wrong","content":"note"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Search(ctx, "secret"); !errors.Is(err, ErrCorruptNote) {
		t.Fatalf("mismatched key accepted: %v", err)
	}
}

func TestMemoryConcurrentWrites(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	// 独立 Store 实例模拟不同 Run/进程，共享同一个目录。
	stores := []*LocalStore{mustStore(t, root), mustStore(t, root)}
	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := stores[i%len(stores)]
			if err := s.Put(ctx, Note{Key: fmt.Sprintf("key-%02d", i), Content: fmt.Sprintf("note-%02d", i)}); err != nil {
				t.Error(err)
			}
			if err := s.Put(ctx, Note{Key: "shared", Content: fmt.Sprintf("writer-%02d", i)}); err != nil {
				t.Error(err)
			}
		}(i)
	}
	wg.Wait()
	for i := 0; i < 32; i++ {
		got, err := stores[0].Search(ctx, fmt.Sprintf("key-%02d", i))
		if err != nil || len(got) != 1 || got[0].Content != fmt.Sprintf("note-%02d", i) {
			t.Fatalf("lost note %d: %+v %v", i, got, err)
		}
	}
	got, err := stores[1].Search(ctx, "shared")
	if err != nil || len(got) != 1 || !strings.HasPrefix(got[0].Content, "writer-") {
		t.Fatalf("torn shared note: %+v %v", got, err)
	}
}
