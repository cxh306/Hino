package runtime

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

const MaxCheckpointBytes = 16 * 1024 * 1024

var (
	ErrCheckpointBusy      = errors.New("checkpoint is locked by another process")
	ErrCheckpointExists    = errors.New("checkpoint already exists; resume it or choose a new file")
	ErrCheckpointUncertain = errors.New("checkpoint contains an in-flight turn; automatic replay is unsafe")
	ErrInvalidCheckpoint   = errors.New("invalid checkpoint")
)

type checkpointPhase string

const (
	checkpointReady     checkpointPhase = "ready"
	checkpointInFlight  checkpointPhase = "in_flight"
	checkpointCompleted checkpointPhase = "completed"
)

type checkpointDocument struct {
	Version    int             `json:"version"`
	Phase      checkpointPhase `json:"phase"`
	Goal       string          `json:"goal"`
	Budget     RunBudget       `json:"budget"`
	HasSummary bool            `json:"has_summary"`
	Result     RunResult       `json:"result"`
}

// CheckpointFile owns a cooperative local writer lock. Use sequentially and
// keep its parent directory trusted. A process crash can leave a lock directory.
type CheckpointFile struct{ path, lock string }

func OpenCheckpointFile(path string) (*CheckpointFile, error) {
	if strings.TrimSpace(path) == "" {
		return nil, ErrInvalidCheckpoint
	}
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
	}
	lock := path + ".lock"
	if err := os.Mkdir(lock, 0700); err != nil {
		if errors.Is(err, os.ErrExist) {
			return nil, fmt.Errorf("%w: %s", ErrCheckpointBusy, lock)
		}
		return nil, err
	}
	return &CheckpointFile{path: path, lock: lock}, nil
}

func (f *CheckpointFile) Close() error {
	if f == nil || f.lock == "" {
		return nil
	}
	if err := os.Remove(f.lock); err != nil {
		return err
	}
	f.lock = ""
	return nil
}

func (f *CheckpointFile) requireOpen() error {
	if f == nil || f.lock == "" {
		return fmt.Errorf("%w: file is closed", ErrInvalidCheckpoint)
	}
	return nil
}

func (f *CheckpointFile) requireNew() error {
	if err := f.requireOpen(); err != nil {
		return err
	}
	_, err := os.Lstat(f.path)
	if err == nil {
		return ErrCheckpointExists
	}
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func (f *CheckpointFile) load() (checkpointDocument, error) {
	var doc checkpointDocument
	if err := f.requireOpen(); err != nil {
		return doc, err
	}
	info, err := os.Lstat(f.path)
	if err != nil {
		return doc, err
	}
	if !info.Mode().IsRegular() || info.Size() > MaxCheckpointBytes {
		return doc, ErrInvalidCheckpoint
	}
	file, err := os.Open(f.path)
	if err != nil {
		return doc, err
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil {
		return doc, err
	}
	if !opened.Mode().IsRegular() || !os.SameFile(info, opened) {
		return doc, ErrInvalidCheckpoint
	}
	raw, err := io.ReadAll(io.LimitReader(file, MaxCheckpointBytes+1))
	if err != nil {
		return doc, err
	}
	if len(raw) > MaxCheckpointBytes || !utf8.Valid(raw) {
		return doc, ErrInvalidCheckpoint
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&doc); err != nil {
		return doc, fmt.Errorf("%w: %v", ErrInvalidCheckpoint, err)
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return doc, ErrInvalidCheckpoint
	}
	if doc.Version != 1 {
		return doc, ErrInvalidCheckpoint
	}
	switch doc.Phase {
	case checkpointReady, checkpointInFlight, checkpointCompleted:
	default:
		return doc, ErrInvalidCheckpoint
	}
	return doc, nil
}

func (f *CheckpointFile) save(doc checkpointDocument) error {
	if err := f.requireOpen(); err != nil {
		return err
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		return err
	}
	if len(raw) > MaxCheckpointBytes {
		return fmt.Errorf("%w: file size limit exceeded", ErrInvalidCheckpoint)
	}
	if info, err := os.Lstat(f.path); err == nil {
		if !info.Mode().IsRegular() {
			return ErrInvalidCheckpoint
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(f.path), ".checkpoint-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if _, err := file.Write(raw); err != nil {
		file.Close()
		return err
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	if err := os.Rename(file.Name(), f.path); err != nil {
		return err
	}
	// Persist the rename as well, on local filesystems supporting directory sync.
	dir, err := os.Open(filepath.Dir(f.path))
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}
