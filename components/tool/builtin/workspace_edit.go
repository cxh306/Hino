package builtin

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// EditFile replaces exactly one occurrence in an existing regular file.
// Writes through this Workspace instance are serialized. External writers and
// independent Workspace instances are not covered by the lock.
func (w *Workspace) EditFile(ctx context.Context, path, old, replacement string) (EditFileOutput, error) {
	if err := ctx.Err(); err != nil {
		return EditFileOutput{}, err
	}
	if w == nil || w.root == "" {
		return EditFileOutput{}, ErrInvalidWorkspace
	}
	if err := validateEditText(old, replacement); err != nil {
		return EditFileOutput{}, err
	}
	if !filepath.IsLocal(path) {
		return EditFileOutput{}, ErrInvalidPath
	}
	for _, part := range strings.Split(filepath.ToSlash(path), "/") {
		if part == ".." || strings.EqualFold(part, ".git") {
			return EditFileOutput{}, ErrInvalidPath
		}
	}
	path = filepath.Clean(path)
	if path == "." {
		return EditFileOutput{}, ErrInvalidPath
	}
	w.editMu.Lock()
	defer w.editMu.Unlock()
	if err := ctx.Err(); err != nil {
		return EditFileOutput{}, err
	}
	root, err := os.OpenRoot(w.root)
	if err != nil {
		return EditFileOutput{}, fmt.Errorf("open workspace: %w", err)
	}
	defer root.Close()
	// Reject even internal symlinks for writes. This check is not a sandbox
	// against hostile concurrent directory changes; os.Root enforces containment.
	current := ""
	for _, part := range strings.Split(filepath.ToSlash(path), "/") {
		current = filepath.Join(current, part)
		info, err := root.Lstat(current)
		if err != nil {
			return EditFileOutput{}, fmt.Errorf("stat edit path: %w", err)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return EditFileOutput{}, ErrEditSymlink
		}
	}
	parent, err := root.OpenRoot(filepath.Dir(path))
	if err != nil {
		return EditFileOutput{}, fmt.Errorf("open edit directory: %w", err)
	}
	defer parent.Close()
	name := filepath.Base(path)
	info, err := parent.Lstat(name)
	if err != nil {
		return EditFileOutput{}, fmt.Errorf("stat edit file: %w", err)
	}
	if !info.Mode().IsRegular() {
		return EditFileOutput{}, ErrNotRegularFile
	}
	data, err := readBoundedRootFile(ctx, parent, name, maxSourceBytes)
	if err != nil {
		return EditFileOutput{}, err
	}
	next, err := replaceUnique(data, old, replacement, maxSourceBytes)
	if err != nil {
		return EditFileOutput{}, err
	}
	if err := atomicEdit(ctx, parent, name, info, data, next); err != nil {
		return EditFileOutput{}, err
	}
	return EditFileOutput{Path: filepath.ToSlash(path), Replacements: 1, BytesBefore: len(data), BytesAfter: len(next)}, nil
}

// atomicEdit stages the new bytes in the same directory. Rename is the commit
// point; no fallible post-commit operation is reported as an edit failure.
func atomicEdit(ctx context.Context, parent *os.Root, name string, original os.FileInfo, before, after []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return fmt.Errorf("generate temp name: %w", err)
	}
	temp := ".hino-edit-" + hex.EncodeToString(random[:])
	f, err := parent.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return fmt.Errorf("create edit temp: %w", err)
	}
	defer func() { _ = f.Close(); _ = parent.Remove(temp) }()
	if _, err := f.Write(after); err != nil {
		return fmt.Errorf("write edit temp: %w", err)
	}
	if err := f.Chmod(original.Mode().Perm()); err != nil {
		return fmt.Errorf("chmod edit temp: %w", err)
	}
	if err := f.Sync(); err != nil {
		return fmt.Errorf("sync edit temp: %w", err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("close edit temp: %w", err)
	}
	// Best-effort conflict detection, not a filesystem compare-and-swap.
	info, err := parent.Lstat(name)
	if err != nil || !info.Mode().IsRegular() || !os.SameFile(original, info) || info.Mode() != original.Mode() {
		return ErrEditChanged
	}
	latest, err := readBoundedRootFile(ctx, parent, name, maxSourceBytes)
	if err != nil {
		return err
	}
	if !bytes.Equal(latest, before) {
		return ErrEditChanged
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := parent.Rename(temp, name); err != nil {
		return fmt.Errorf("commit edit: %w", err)
	}
	return nil
}
