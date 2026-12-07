package artifact

import (
	"bufio"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"unicode/utf8"
)

var artifactIDPattern = regexp.MustCompile(`^artifact-[a-zA-Z0-9_-]{1,64}$`)

type LocalStore struct{ root string }

var _ Store = (*LocalStore)(nil)

// NewLocalStore 为每次 Run 创建私有目录。root 必须是可信的本地目录。
func NewLocalStore(root string) (*LocalStore, error) {
	if strings.TrimSpace(root) == "" {
		return nil, errors.New("artifact root is required")
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(abs, 0700); err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp(abs, "run-*")
	if err != nil {
		return nil, err
	}
	return &LocalStore{root: dir}, nil
}

func (s *LocalStore) Root() string { return s.root }

func (s *LocalStore) Save(ctx context.Context, content string) (Ref, error) {
	if err := ctx.Err(); err != nil {
		return Ref{}, err
	}
	if !utf8.ValidString(content) {
		return Ref{}, ErrInvalidUTF8
	}
	f, err := os.CreateTemp(s.root, "artifact-*")
	if err != nil {
		return Ref{}, err
	}
	n, writeErr := f.WriteString(content)
	if writeErr == nil && n != len(content) {
		writeErr = io.ErrShortWrite
	}
	if err := errors.Join(writeErr, f.Close(), ctx.Err()); err != nil {
		return Ref{}, errors.Join(err, os.Remove(f.Name()))
	}
	return Ref{ID: filepath.Base(f.Name()), Bytes: int64(n), Runes: utf8.RuneCountInString(content)}, nil
}

func (s *LocalStore) Read(ctx context.Context, id string, offset, limit int) (Page, error) {
	if err := ctx.Err(); err != nil {
		return Page{}, err
	}
	if !artifactIDPattern.MatchString(id) {
		return Page{}, ErrInvalidID
	}
	if offset < 0 || limit <= 0 || limit > MaxReadRunes {
		return Page{}, ErrInvalidRange
	}
	path := filepath.Join(s.root, id)
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return Page{}, ErrNotFound
	}
	if err != nil {
		return Page{}, err
	}
	if !info.Mode().IsRegular() {
		return Page{}, ErrInvalidID
	}
	// 一个 rune 至少一个 byte；先拒绝明显超范围的 offset。
	if int64(offset) > info.Size() {
		return Page{}, ErrInvalidRange
	}
	// 与现有文件工具一致，避免 FIFO 被并发替换后阻塞打开。
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return Page{}, err
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil {
		return Page{}, err
	}
	if !opened.Mode().IsRegular() || !os.SameFile(info, opened) {
		return Page{}, ErrInvalidID
	}
	reader := bufio.NewReader(f)
	for i := 0; i < offset; i++ {
		_, err := readRune(ctx, reader)
		if errors.Is(err, io.EOF) {
			return Page{}, ErrInvalidRange
		}
		if err != nil {
			return Page{}, err
		}
	}
	var content strings.Builder
	count := 0
	for count < limit {
		r, err := readRune(ctx, reader)
		if errors.Is(err, io.EOF) {
			return Page{Content: content.String(), NextOffset: offset + count, EOF: true}, nil
		}
		if err != nil {
			return Page{}, err
		}
		content.WriteRune(r)
		count++
	}
	// 正好读满一页时也要准确判断 EOF。
	_, err = readRune(ctx, reader)
	if err != nil && !errors.Is(err, io.EOF) {
		return Page{}, err
	}
	return Page{Content: content.String(), NextOffset: offset + count, EOF: errors.Is(err, io.EOF)}, nil
}

func readRune(ctx context.Context, reader *bufio.Reader) (rune, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	r, size, err := reader.ReadRune()
	if err != nil {
		return 0, err
	}
	if r == utf8.RuneError && size == 1 {
		return 0, ErrInvalidUTF8
	}
	return r, nil
}
