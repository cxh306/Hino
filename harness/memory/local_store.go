package memory

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"
)

// LocalStore 的 root 由用户可信配置提供，是跨 Run 的记忆命名空间。
// Store 不持有可变缓存；每个 key 单独落盘，原子替换。
type LocalStore struct{ root string }

func NewLocalStore(root string) (*LocalStore, error) {
	if strings.TrimSpace(root) == "" {
		return nil, errors.New("memory directory is required")
	}
	root, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(root, 0700); err != nil {
		return nil, err
	}
	info, err := os.Lstat(root)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, errors.New("memory root must be a real directory")
	}
	return &LocalStore{root: root}, nil
}

func noteFilename(key string) string {
	return fmt.Sprintf("%x.json", sha256.Sum256([]byte(key)))
}

func isNoteFilename(name string) bool {
	if len(name) != 69 || !strings.HasSuffix(name, ".json") {
		return false
	}
	_, err := hex.DecodeString(name[:64])
	return err == nil && strings.ToLower(name) == name
}

// Put 是显式写入。相同规范化 key 更新旧值，不累计重复记忆。
func (s *LocalStore) Put(ctx context.Context, note Note) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	note, err := normalizeNote(note)
	if err != nil {
		return err
	}
	data, err := json.Marshal(note)
	if err != nil {
		return err
	}
	if len(data) > maxFileBytes {
		return ErrInvalidNote
	}
	file, err := os.CreateTemp(s.root, ".memory-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, writeErr := file.Write(data)
	closeErr := file.Close()
	if err := errors.Join(writeErr, closeErr, ctx.Err()); err != nil {
		return err
	}
	// 临时文件与目标文件在同一目录。POSIX rename 原子替换旧记录。
	return os.Rename(file.Name(), filepath.Join(s.root, noteFilename(note.Key)))
}

func (s *LocalStore) Delete(ctx context.Context, key string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	key, err := normalizeKey(key)
	if err != nil {
		return err
	}
	err = os.Remove(filepath.Join(s.root, noteFilename(key)))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// Search 使用大小写不敏感的关键词子串匹配。先匹配更具体的长 key，
// 同长度按 key 排序。最多返回 MaxRetrieved 条，不使用模型或向量检索。
func (s *LocalStore) Search(ctx context.Context, query string) ([]Note, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	query = strings.ToLower(query)
	entries, err := os.ReadDir(s.root)
	if err != nil {
		return nil, err
	}
	var matches []Note
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !isNoteFilename(entry.Name()) {
			continue
		}
		note, err := s.readNote(entry.Name())
		if errors.Is(err, os.ErrNotExist) {
			continue // 另一进程刚删除记录
		}
		if err != nil {
			return nil, err
		}
		if !strings.Contains(query, note.Key) {
			continue
		}
		matches = append(matches, note)
		sort.Slice(matches, func(i, j int) bool {
			ni, nj := utf8.RuneCountInString(matches[i].Key), utf8.RuneCountInString(matches[j].Key)
			if ni != nj {
				return ni > nj
			}
			return matches[i].Key < matches[j].Key
		})
		if len(matches) > MaxRetrieved {
			matches = matches[:MaxRetrieved]
		}
	}
	return matches, ctx.Err()
}

func (s *LocalStore) readNote(name string) (Note, error) {
	path := filepath.Join(s.root, name)
	// Put 通过原子替换发布记录；只接受普通文件，不跟随符号链接。
	info, err := os.Lstat(path)
	if err != nil {
		return Note{}, err
	}
	if !info.Mode().IsRegular() {
		return Note{}, ErrCorruptNote
	}
	file, err := os.Open(path)
	if err != nil {
		return Note{}, err
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil {
		return Note{}, err
	}
	if !opened.Mode().IsRegular() || !os.SameFile(info, opened) {
		// 同一 key 正在替换时，本次读失败而不是接受未经检查的文件。
		return Note{}, fmt.Errorf("%w: memory file changed while opening", ErrCorruptNote)
	}
	data, err := io.ReadAll(io.LimitReader(file, maxFileBytes+1))
	if err != nil {
		return Note{}, err
	}
	var note Note
	if len(data) > maxFileBytes || !utf8.Valid(data) || json.Unmarshal(data, &note) != nil {
		return Note{}, ErrCorruptNote
	}
	note, err = normalizeNote(note)
	if err != nil || noteFilename(note.Key) != name {
		return Note{}, ErrCorruptNote
	}
	return note, nil
}
