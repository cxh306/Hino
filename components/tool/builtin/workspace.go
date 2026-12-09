package builtin

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"sync"
)

const maxSourceBytes = 4 * 1024 * 1024

// Workspace owns a trusted immutable root path and serializes its own writes.
// It owns no open file descriptors; each operation opens and closes its root.
type Workspace struct {
	root    string
	writeMu sync.Mutex
}

func NewWorkspace(root string) (*Workspace, error) {
	if strings.TrimSpace(root) == "" {
		return nil, ErrInvalidPath
	}
	abs, err := validateRoot(root)
	if err != nil {
		return nil, err
	}
	return &Workspace{root: abs}, nil
}

// ReadFile reads an inclusive, one-based line range. Zero means omitted.
func (w *Workspace) ReadFile(ctx context.Context, path string, start, end int) (ReadFileOutput, error) {
	if err := ctx.Err(); err != nil {
		return ReadFileOutput{}, err
	}
	if w == nil || w.root == "" {
		return ReadFileOutput{}, ErrInvalidWorkspace
	}
	if err := validateLineRange(start, end); err != nil {
		return ReadFileOutput{}, err
	}
	if !filepath.IsLocal(path) {
		return ReadFileOutput{}, ErrInvalidPath
	}
	for _, part := range strings.Split(filepath.ToSlash(path), "/") {
		if part == ".." {
			return ReadFileOutput{}, ErrInvalidPath
		}
	}
	path = filepath.Clean(path)
	data, err := readBoundedFile(ctx, w.root, path, maxSourceBytes)
	if err != nil {
		return ReadFileOutput{}, err
	}
	// UTF-8 validation alone accepts NUL bytes in some binary files.
	if bytes.IndexByte(data, 0) >= 0 {
		return ReadFileOutput{}, ErrInvalidText
	}
	result, err := selectFileLines(data, start, end)
	if err != nil {
		return ReadFileOutput{}, err
	}
	if err := ctx.Err(); err != nil {
		return ReadFileOutput{}, err
	}
	result.Path = filepath.ToSlash(path)
	return result, nil
}
