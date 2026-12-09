package builtin

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// rejectWorkspaceSymlinks is a best-effort policy check, not protection from
// hostile concurrent directory changes. os.Root supplies containment.
func rejectWorkspaceSymlinks(root *os.Root, path string) error {
	if path == "." {
		return nil
	}
	current := ""
	for _, part := range strings.Split(filepath.ToSlash(path), "/") {
		current = filepath.Join(current, part)
		info, err := root.Lstat(current)
		if err != nil {
			return fmt.Errorf("stat workspace path: %w", err)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return ErrEditSymlink
		}
	}
	return nil
}

// WriteFile creates a new regular UTF-8 file. It never overwrites existing
// paths, including symlinks, and never creates parent directories.
func (w *Workspace) WriteFile(ctx context.Context, path, content string) (WriteFileOutput, error) {
	if err := ctx.Err(); err != nil {
		return WriteFileOutput{}, err
	}
	if w == nil || w.root == "" {
		return WriteFileOutput{}, ErrInvalidWorkspace
	}
	if err := validateWriteContent(content); err != nil {
		return WriteFileOutput{}, err
	}
	path, err := validateWorkspaceWritePath(path)
	if err != nil {
		return WriteFileOutput{}, err
	}
	w.writeMu.Lock()
	defer w.writeMu.Unlock()
	if err := ctx.Err(); err != nil {
		return WriteFileOutput{}, err
	}
	root, err := os.OpenRoot(w.root)
	if err != nil {
		return WriteFileOutput{}, fmt.Errorf("open workspace: %w", err)
	}
	defer root.Close()
	dir := filepath.Dir(path)
	if err := rejectWorkspaceSymlinks(root, dir); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return WriteFileOutput{}, ErrWriteParentMissing
		}
		return WriteFileOutput{}, err
	}
	parent, err := root.OpenRoot(dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return WriteFileOutput{}, ErrWriteParentMissing
		}
		return WriteFileOutput{}, fmt.Errorf("open write directory: %w", err)
	}
	defer parent.Close()
	name := filepath.Base(path)
	// Fast rejection only. Link itself enforces no-replace even if another
	// process creates the target after this check.
	if _, err := parent.Lstat(name); err == nil {
		return WriteFileOutput{}, ErrWriteExists
	} else if !errors.Is(err, fs.ErrNotExist) {
		return WriteFileOutput{}, fmt.Errorf("stat write target: %w", err)
	}
	if err := publishNewFile(ctx, parent, name, []byte(content)); err != nil {
		return WriteFileOutput{}, err
	}
	return WriteFileOutput{Path: filepath.ToSlash(path), BytesWritten: len(content), Created: true}, nil
}
