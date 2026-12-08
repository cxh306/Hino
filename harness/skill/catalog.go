// Package skill discovers local, explicitly enabled procedural knowledge.
package skill

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"
)

const (
	MaxSkills            = 16
	MaxFileBytes         = 32 * 1024
	MaxDescriptionRunes  = 256
	MaxInstructionsRunes = 6000
)

var (
	ErrInvalidSkill = errors.New("invalid skill")
	ErrUnknownSkill = errors.New("unknown skill")
	namePattern     = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
)

type Metadata struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

type Document struct {
	Name         string `json:"name"`
	Instructions string `json:"instructions"`
}

type entry struct {
	metadata Metadata
	document Document
}

// Catalog is an immutable snapshot. Metadata is disclosed to the model at
// bootstrap; instructions are disclosed only when load_skill is called.
type Catalog struct {
	metadata  []Metadata
	documents map[string]Document
}

// Discover accepts an explicitly trusted local directory of skill directories.
// It does not execute scripts, follow symlinks or recursively discover files.
func Discover(ctx context.Context, root string) (*Catalog, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(root) == "" {
		return nil, fmt.Errorf("%w: empty root", ErrInvalidSkill)
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	info, err := os.Lstat(abs)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%w: root must be a real directory", ErrInvalidSkill)
	}
	entries, err := os.ReadDir(abs)
	if err != nil {
		return nil, err
	}
	catalog := &Catalog{documents: make(map[string]Document)}
	for _, item := range entries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if item.Type()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("%w: symlink %q", ErrInvalidSkill, item.Name())
		}
		if !item.IsDir() {
			continue
		}
		if len(catalog.metadata) == MaxSkills {
			return nil, fmt.Errorf("%w: too many skills (max %d)", ErrInvalidSkill, MaxSkills)
		}
		name := item.Name()
		if len(name) > 64 || !namePattern.MatchString(name) {
			return nil, fmt.Errorf("%w: directory name %q", ErrInvalidSkill, name)
		}
		data, err := readSkill(filepath.Join(abs, name, "SKILL.md"))
		if err != nil {
			return nil, fmt.Errorf("skill %q: %w", name, err)
		}
		e, err := parse(data)
		if err != nil {
			return nil, fmt.Errorf("skill %q: %w", name, err)
		}
		if e.metadata.Name != name {
			return nil, fmt.Errorf("%w: directory/name mismatch for %q", ErrInvalidSkill, name)
		}
		catalog.metadata = append(catalog.metadata, e.metadata)
		catalog.documents[name] = e.document
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(catalog.metadata) == 0 {
		return nil, fmt.Errorf("%w: no skills found", ErrInvalidSkill)
	}
	return catalog, nil
}

func readSkill(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%w: SKILL.md must be a regular file", ErrInvalidSkill)
	}
	if info.Size() > MaxFileBytes {
		return nil, fmt.Errorf("%w: file too large", ErrInvalidSkill)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !opened.Mode().IsRegular() || !os.SameFile(info, opened) {
		return nil, fmt.Errorf("%w: file changed while opening", ErrInvalidSkill)
	}
	data, err := io.ReadAll(io.LimitReader(f, MaxFileBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > MaxFileBytes || !utf8.Valid(data) {
		return nil, fmt.Errorf("%w: invalid size or UTF-8", ErrInvalidSkill)
	}
	return data, nil
}

// parse implements a deliberately narrow YAML frontmatter profile: exactly
// name and description, each a single plain or JSON-double-quoted scalar.
// It is not a general YAML parser or a full Agent Skills validator.
func parse(data []byte) (entry, error) {
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	if !utf8.ValidString(text) || strings.ContainsAny(text, "\x00\r") {
		return entry{}, ErrInvalidSkill
	}
	lines := strings.Split(text, "\n")
	if len(lines) < 5 || lines[0] != "---" {
		return entry{}, fmt.Errorf("%w: missing frontmatter", ErrInvalidSkill)
	}
	fields := make(map[string]string, 2)
	end := -1
	for i := 1; i < len(lines); i++ {
		line := lines[i]
		if line == "---" {
			end = i
			break
		}
		key, raw, ok := strings.Cut(line, ":")
		if !ok || (key != "name" && key != "description") {
			return entry{}, fmt.Errorf("%w: only name and description are supported", ErrInvalidSkill)
		}
		if _, exists := fields[key]; exists {
			return entry{}, fmt.Errorf("%w: duplicate field %q", ErrInvalidSkill, key)
		}
		value, err := scalar(strings.TrimSpace(raw))
		if err != nil {
			return entry{}, fmt.Errorf("%w: %s", err, key)
		}
		fields[key] = value
	}
	name, desc := fields["name"], fields["description"]
	if end < 0 || len(name) > 64 || !namePattern.MatchString(name) || desc == "" || utf8.RuneCountInString(desc) > MaxDescriptionRunes {
		return entry{}, fmt.Errorf("%w: invalid metadata", ErrInvalidSkill)
	}
	body := strings.TrimSpace(strings.Join(lines[end+1:], "\n"))
	if body == "" || utf8.RuneCountInString(body) > MaxInstructionsRunes {
		return entry{}, fmt.Errorf("%w: invalid instruction length", ErrInvalidSkill)
	}
	return entry{Metadata{name, desc}, Document{name, body}}, nil
}

func scalar(raw string) (string, error) {
	if raw == "" {
		return "", ErrInvalidSkill
	}
	if raw[0] == '"' {
		var value string
		if err := json.Unmarshal([]byte(raw), &value); err != nil || strings.TrimSpace(value) != value || value == "" || strings.ContainsAny(value, "\r\n\x00\t") {
			return "", ErrInvalidSkill
		}
		return value, nil
	}
	// Reject YAML collections, tags, aliases, multiline values, comments and
	// ambiguous mapping syntax. Prefer double quotes for punctuation-heavy text.
	if strings.ContainsRune("'[]{}|>&*!%@`#?:,", rune(raw[0])) || strings.Contains(raw, ": ") || strings.Contains(raw, " #") || strings.ContainsAny(raw, "\t\r\n\x00") {
		return "", ErrInvalidSkill
	}
	switch strings.ToLower(raw) {
	case "null", "true", "false", "~":
		return "", ErrInvalidSkill
	}
	return raw, nil
}

func (c *Catalog) Metadata() []Metadata { return append([]Metadata(nil), c.metadata...) }

func (c *Catalog) Load(ctx context.Context, name string) (Document, error) {
	if err := ctx.Err(); err != nil {
		return Document{}, err
	}
	doc, ok := c.documents[name]
	if !ok {
		return Document{}, ErrUnknownSkill
	}
	return doc, nil
}
