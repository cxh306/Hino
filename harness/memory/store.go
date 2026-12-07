package memory

import (
	"errors"
	"strings"
	"unicode/utf8"
)

const (
	MaxKeyRunes  = 128
	MaxNoteRunes = 512
	MaxRetrieved = 3
	maxFileBytes = 8192
)

var (
	ErrInvalidNote = errors.New("invalid memory note")
	ErrCorruptNote = errors.New("invalid memory file")
)

// Note 是用户显式保存的、可重复使用的信息，不是当前运行证据。
type Note struct {
	Key     string `json:"key"`
	Content string `json:"content"`
}

func normalizeKey(key string) (string, error) {
	if !utf8.ValidString(key) {
		return "", ErrInvalidNote
	}
	key = strings.ToLower(strings.TrimSpace(key))
	if !utf8.ValidString(key) || key == "" || utf8.RuneCountInString(key) > MaxKeyRunes {
		return "", ErrInvalidNote
	}
	return key, nil
}

func normalizeNote(note Note) (Note, error) {
	key, err := normalizeKey(note.Key)
	if err != nil {
		return Note{}, err
	}
	note.Key = key
	note.Content = strings.TrimSpace(note.Content)
	if !utf8.ValidString(note.Content) || note.Content == "" || utf8.RuneCountInString(note.Content) > MaxNoteRunes {
		return Note{}, ErrInvalidNote
	}
	return note, nil
}
