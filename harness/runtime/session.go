package runtime

import (
	"errors"
	"slices"
	"sync"

	"hino/schema"
)

var (
	ErrInvalidSession = errors.New("session is required")
	ErrSessionBusy    = errors.New("session already has an active run")
)

// Session holds successful user/assistant turns, not execution state.
// Its zero value is ready to use. Do not copy a Session after use.
type Session struct {
	mu      sync.Mutex
	history []schema.Message
	running bool
}

func NewSession() *Session { return &Session{} }

// History returns a snapshot of committed conversation turns only.
func (s *Session) History() []schema.Message {
	s.mu.Lock()
	defer s.mu.Unlock()
	// Only plain user and assistant messages can be stored here.
	return slices.Clone(s.history)
}

func (s *Session) begin() ([]schema.Message, error) {
	if s == nil {
		return nil, ErrInvalidSession
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.running {
		return nil, ErrSessionBusy
	}
	s.running = true
	return slices.Clone(s.history), nil
}

func (s *Session) complete(prompt, answer string, commit bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if commit {
		s.history = append(s.history, schema.UserMessage(prompt), schema.AssistantMessage(answer))
	}
	s.running = false
}
