package artifact

import (
	"context"
	"errors"
)

const (
	MaxReadRunes   = 1000
	ReadToolName   = "read_artifact"
	MinResultRunes = 512
)

var (
	ErrInvalidID    = errors.New("invalid artifact ID")
	ErrInvalidRange = errors.New("invalid artifact read range")
	ErrNotFound     = errors.New("artifact not found")
	ErrInvalidUTF8  = errors.New("invalid UTF-8 artifact content")
)

type Ref struct {
	ID    string
	Bytes int64
	Runes int
}

type Page struct {
	Content    string `json:"content"`
	NextOffset int    `json:"next_offset"`
	EOF        bool   `json:"eof"`
}

type Store interface {
	Save(ctx context.Context, content string) (Ref, error)
	Read(ctx context.Context, id string, offset, limit int) (Page, error)
}
