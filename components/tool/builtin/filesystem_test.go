package builtin

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func writeTestFile(
	t *testing.T,
	root string,
	name string,
	data []byte,
) {
	t.Helper()

	path := filepath.Join(root, name)

	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
}

func TestReadBoundedFile(t *testing.T) {
	root := t.TempDir()

	writeTestFile(t, root, "config.yaml", []byte("port: 8090"))

	got, err := readBoundedFile(
		context.Background(),
		root,
		"config.yaml",
		1024,
	)
	if err != nil {
		t.Fatal(err)
	}

	if string(got) != "port: 8090" {
		t.Fatalf("unexpected content: %q", got)
	}
}

func TestReadBoundedFileTraversal(t *testing.T) {
	root := t.TempDir()

	paths := []string{
		"../secret.txt",
		"../../etc/passwd",
		"/etc/passwd",
		"",
	}

	for _, path := range paths {
		_, err := readBoundedFile(
			context.Background(),
			root,
			path,
			1024,
		)

		if !errors.Is(err, ErrInvalidPath) {
			t.Errorf("path=%q, err=%v", path, err)
		}
	}
}

func TestReadBoundedFileSymlink(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()

	writeTestFile(
		t, outside, "secret.txt", []byte("secret"),
	)

	err := os.Symlink(
		filepath.Join(outside, "secret.txt"),
		filepath.Join(root, "link.txt"),
	)
	if err != nil {
		t.Fatal(err)
	}

	data, err := readBoundedFile(
		context.Background(),
		root,
		"link.txt",
		1024,
	)

	if err == nil || data != nil {
		t.Fatal("symlink escaping root must be rejected")
	}
}

func TestReadBoundedFileSize(t *testing.T) {
	root := t.TempDir()

	writeTestFile(t, root, "exact.txt", []byte("1234"))
	writeTestFile(t, root, "large.txt", []byte("12345"))

	data, err := readBoundedFile(
		context.Background(), root, "exact.txt", 4,
	)
	if err != nil || string(data) != "1234" {
		t.Fatalf("data=%q, err=%v", data, err)
	}

	_, err = readBoundedFile(
		context.Background(), root, "large.txt", 4,
	)

	if !errors.Is(err, ErrFileTooLarge) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestReadBoundedFileNotRegular(t *testing.T) {
	root := t.TempDir()

	if err := os.Mkdir(
		filepath.Join(root, "directory"), 0700,
	); err != nil {
		t.Fatal(err)
	}

	_, err := readBoundedFile(
		context.Background(),
		root,
		"directory",
		1024,
	)

	if !errors.Is(err, ErrNotRegularFile) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestReadBoundedFileInvalidUTF8(t *testing.T) {
	root := t.TempDir()

	writeTestFile(t, root, "binary.txt", []byte{0xff, 0xfe})

	_, err := readBoundedFile(
		context.Background(),
		root,
		"binary.txt",
		1024,
	)

	if !errors.Is(err, ErrInvalidText) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestReadBoundedFileCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := readBoundedFile(
		ctx, t.TempDir(), "config.yaml", 1024,
	)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("unexpected error: %v", err)
	}
}
