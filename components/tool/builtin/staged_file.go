package builtin

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
)

// The narrow filesystem boundary is implemented by *os.Root in production.
// Tests can exercise staging and exclusive publication without an Agent.
type stagingDir interface {
	OpenFile(string, int, os.FileMode) (*os.File, error)
	Remove(string) error
}

type publishingDir interface {
	stagingDir
	Link(string, string) error
}

// stageWorkspaceFile writes and closes a private same-directory temporary
// file. The caller owns cleanup after success; failure cleans up internally.
func stageWorkspaceFile(ctx context.Context, parent stagingDir, prefix string, data []byte, mode os.FileMode) (string, func(), error) {
	if err := ctx.Err(); err != nil {
		return "", nil, err
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return "", nil, fmt.Errorf("generate temp name: %w", err)
	}
	temp := prefix + hex.EncodeToString(random[:])
	f, err := parent.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return "", nil, fmt.Errorf("create workspace temp: %w", err)
	}
	cleanup := func() { _ = parent.Remove(temp) }
	ok := false
	defer func() {
		_ = f.Close()
		if !ok {
			cleanup()
		}
	}()
	n, err := f.Write(data)
	if err != nil {
		return "", nil, fmt.Errorf("write workspace temp: %w", err)
	}
	if n != len(data) {
		return "", nil, io.ErrShortWrite
	}
	if err := f.Chmod(mode.Perm()); err != nil {
		return "", nil, fmt.Errorf("chmod workspace temp: %w", err)
	}
	if err := f.Sync(); err != nil {
		return "", nil, fmt.Errorf("sync workspace temp: %w", err)
	}
	if err := f.Close(); err != nil {
		return "", nil, fmt.Errorf("close workspace temp: %w", err)
	}
	ok = true
	return temp, cleanup, nil
}

// publishNewFile uses a hard link as the no-replace commit point. It never
// falls back to rename or an in-place write if links are unsupported.
func publishNewFile(ctx context.Context, parent publishingDir, name string, data []byte) error {
	temp, cleanup, err := stageWorkspaceFile(ctx, parent, ".hino-write-", data, 0600)
	if err != nil {
		return err
	}
	defer cleanup()
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := parent.Link(temp, name); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return ErrWriteExists
		}
		return fmt.Errorf("publish new workspace file: %w", err)
	}
	return nil
}
