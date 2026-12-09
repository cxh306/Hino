package builtin

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// Test adapter only; production uses *os.Root, not path joining.
type testPublishingDir string

func (d testPublishingDir) OpenFile(name string, flag int, mode os.FileMode) (*os.File, error) {
	return os.OpenFile(filepath.Join(string(d), name), flag, mode)
}
func (d testPublishingDir) Remove(name string) error {
	return os.Remove(filepath.Join(string(d), name))
}
func (d testPublishingDir) Link(old, new string) error {
	return os.Link(filepath.Join(string(d), old), filepath.Join(string(d), new))
}

type failingLinkDir struct{ testPublishingDir }

func (d failingLinkDir) Link(_, _ string) error { return fs.ErrPermission }

func TestPublishNewFile(t *testing.T) {
	d := testPublishingDir(t.TempDir())
	ctx := context.Background()
	for _, tc := range []struct{ name, content string }{{"a.go", "package demo\r\n// 中文\r\n"}, {"empty", ""}} {
		if err := publishNewFile(ctx, d, tc.name, []byte(tc.content)); err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(string(d), tc.name)
		b, err := os.ReadFile(p)
		if err != nil || string(b) != tc.content {
			t.Fatalf("%q %v", b, err)
		}
		info, err := os.Stat(p)
		if err != nil || info.Mode().Perm() != 0600 {
			t.Fatalf("%v %v", info, err)
		}
		if err := publishNewFile(ctx, d, tc.name, []byte("overwrite")); !errors.Is(err, ErrWriteExists) {
			t.Fatalf("unexpected error %v", err)
		}
		b, err = os.ReadFile(p)
		if err != nil || string(b) != tc.content {
			t.Fatalf("overwritten: %q %v", b, err)
		}
	}
	if err := os.Symlink("missing", filepath.Join(string(d), "dangling")); err != nil {
		t.Fatal(err)
	}
	if err := publishNewFile(ctx, d, "dangling", []byte("new")); !errors.Is(err, ErrWriteExists) {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(string(d), "directory"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := publishNewFile(ctx, d, "directory", []byte("new")); !errors.Is(err, ErrWriteExists) {
		t.Fatal(err)
	}
	assertNoStageFiles(t, string(d))
}

func TestPublishNewFileConcurrent(t *testing.T) {
	d := testPublishingDir(t.TempDir())
	type result struct {
		data string
		err  error
	}
	start := make(chan struct{})
	results := make(chan result, 16)
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			data := fmt.Sprintf("writer-%d", i)
			results <- result{data, publishNewFile(context.Background(), d, "target", []byte(data))}
		}(i)
	}
	close(start)
	wg.Wait()
	close(results)
	count := 0
	winner := ""
	for r := range results {
		if r.err == nil {
			count++
			winner = r.data
		} else if !errors.Is(r.err, ErrWriteExists) {
			t.Fatal(r.err)
		}
	}
	b, err := os.ReadFile(filepath.Join(string(d), "target"))
	if count != 1 || err != nil || string(b) != winner {
		t.Fatalf("successes=%d winner=%q data=%q err=%v", count, winner, b, err)
	}
	assertNoStageFiles(t, string(d))
}

func TestPublishNewFileFailureCleanup(t *testing.T) {
	d := testPublishingDir(t.TempDir())
	if err := publishNewFile(context.Background(), failingLinkDir{d}, "target", []byte("data")); !errors.Is(err, fs.ErrPermission) {
		t.Fatal(err)
	}
	if entries, err := os.ReadDir(string(d)); err != nil || len(entries) != 0 {
		t.Fatalf("%v %v", entries, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := publishNewFile(ctx, d, "target", []byte("data")); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if entries, err := os.ReadDir(string(d)); err != nil || len(entries) != 0 {
		t.Fatalf("%v %v", entries, err)
	}
}

func TestStageWorkspaceFilePreservesMode(t *testing.T) {
	d := testPublishingDir(t.TempDir())
	name, cleanup, err := stageWorkspaceFile(context.Background(), d, ".hino-edit-", []byte("next"), 0750)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	p := filepath.Join(string(d), name)
	info, err := os.Stat(p)
	if err != nil || info.Mode().Perm() != 0750 {
		t.Fatalf("%v %v", info, err)
	}
	b, err := os.ReadFile(p)
	if err != nil || string(b) != "next" {
		t.Fatalf("%q %v", b, err)
	}
	cleanup()
	assertNoStageFiles(t, string(d))
}

func assertNoStageFiles(t *testing.T, root string) {
	t.Helper()
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".hino-") {
			t.Fatalf("leaked temporary file %s", entry.Name())
		}
	}
}

func TestValidateWriteContent(t *testing.T) {
	for _, tc := range []struct {
		name, content string
		want          error
	}{
		{"empty", "", nil}, {"unicode", "中文\r\n", nil}, {"limit", strings.Repeat("x", maxWriteContentBytes), nil},
		{"too large", strings.Repeat("中", maxWriteContentBytes/3+1), ErrInvalidWriteText}, {"nul", "a\x00", ErrInvalidWriteText}, {"invalid UTF8", string([]byte{0xff}), ErrInvalidWriteText},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := validateWriteContent(tc.content); !errors.Is(err, tc.want) {
				t.Fatalf("%v want %v", err, tc.want)
			}
		})
	}
}

func TestValidateWorkspaceWritePath(t *testing.T) {
	for _, path := range []string{"", ".", "../a", "a/../b", "/etc/passwd", ".git/config", "a/.GIT/config", "a\x00b"} {
		if _, err := validateWorkspaceWritePath(path); !errors.Is(err, ErrInvalidPath) {
			t.Fatalf("accepted %q: %v", path, err)
		}
	}
	for _, path := range []string{"a.go", "src/a.go", "./a.go", "a//b"} {
		if got, err := validateWorkspaceWritePath(path); err != nil || got != filepath.Clean(path) {
			t.Fatalf("%q %v", got, err)
		}
	}
}
