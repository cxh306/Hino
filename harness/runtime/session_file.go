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

	"hino/schema"
)

const MaxSessionFileBytes = 4 * 1024 * 1024

var ErrSessionFileBusy = errors.New("session file is locked by another chat")

type sessionTurn struct {
	User      string `json:"user"`
	Assistant string `json:"assistant"`
}

type sessionDocument struct {
	Version int           `json:"version"`
	Turns   []sessionTurn `json:"turns"`
}

// SessionFile owns an exclusive cooperative writer lock until Close.
// The caller must use it sequentially. The parent directory is trusted.
// A crash can leave a lock directory; remove it only after confirming no writer exists.
type SessionFile struct {
	path string
	lock string
}

func OpenSessionFile(path string) (*SessionFile, error) {
	if strings.TrimSpace(path) == "" {
		return nil, errors.New("session file path is required")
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
			return nil, fmt.Errorf("%w: %s", ErrSessionFileBusy, lock)
		}
		return nil, err
	}
	return &SessionFile{path: path, lock: lock}, nil
}

func (f *SessionFile) Close() error {
	if f.lock == "" {
		return nil
	}
	if err := os.Remove(f.lock); err != nil {
		return err
	}
	f.lock = ""
	return nil
}

// Load reconstructs only committed dialogue, never runtime resources or tool calls.
func (f *SessionFile) Load() (*Session, error) {
	if f.lock == "" {
		return nil, errors.New("session file is closed")
	}
	info, err := os.Lstat(f.path)
	if errors.Is(err, os.ErrNotExist) {
		return NewSession(), nil
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > MaxSessionFileBytes {
		return nil, errors.New("invalid session file type or size")
	}
	file, err := os.Open(f.path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !opened.Mode().IsRegular() || !os.SameFile(info, opened) {
		return nil, errors.New("session file changed while opening")
	}
	raw, err := io.ReadAll(io.LimitReader(file, MaxSessionFileBytes+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > MaxSessionFileBytes || !utf8.Valid(raw) {
		return nil, errors.New("invalid session file size or encoding")
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var doc sessionDocument
	if err := decoder.Decode(&doc); err != nil {
		return nil, fmt.Errorf("decode session: %w", err)
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return nil, errors.New("unexpected data after session document")
	}
	if doc.Version != 1 || doc.Turns == nil {
		return nil, errors.New("unsupported or incomplete session document")
	}
	s := NewSession()
	for _, turn := range doc.Turns {
		if strings.TrimSpace(turn.User) == "" {
			return nil, errors.New("session contains an empty user prompt")
		}
		s.history = append(s.history, schema.UserMessage(turn.User), schema.AssistantMessage(turn.Assistant))
	}
	return s, nil
}

// Save publishes the complete committed dialogue with one atomic rename on
// the local filesystem. A failed write before rename preserves the old file.
func (f *SessionFile) Save(s *Session) error {
	if f.lock == "" {
		return errors.New("session file is closed")
	}
	if s == nil {
		return ErrInvalidSession
	}
	history := s.History()
	if len(history)%2 != 0 {
		return errors.New("invalid session history")
	}
	doc := sessionDocument{Version: 1, Turns: make([]sessionTurn, 0, len(history)/2)}
	for i := 0; i < len(history); i += 2 {
		u, a := history[i], history[i+1]
		if u.Role != schema.RoleUser || a.Role != schema.RoleAssistant || strings.TrimSpace(u.Content) == "" || !utf8.ValidString(u.Content) || !utf8.ValidString(a.Content) {
			return errors.New("invalid session turn")
		}
		doc.Turns = append(doc.Turns, sessionTurn{User: u.Content, Assistant: a.Content})
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		return err
	}
	if len(raw) > MaxSessionFileBytes {
		return errors.New("session exceeds file size limit")
	}
	if info, err := os.Lstat(f.path); err == nil {
		if !info.Mode().IsRegular() {
			return errors.New("session destination must be a regular file")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(f.path), ".session-*.tmp")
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
	return os.Rename(file.Name(), f.path)
}
