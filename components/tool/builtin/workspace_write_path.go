package builtin

import (
	"path/filepath"
	"strings"
	"unicode/utf8"
)

const (
	maxWriteContentBytes               = 64 * 1024
	ErrInvalidWriteText   builtinError = "invalid file content; expected valid UTF-8 without NUL, at most 64 KiB"
	ErrWriteExists        builtinError = "target path already exists; use edit_file for an existing source file"
	ErrWriteParentMissing builtinError = "parent directory does not exist; write_file does not create directories"
)

// Validate the raw path before cleaning it so a/../b cannot bypass policy.
func validateWorkspaceWritePath(path string) (string, error) {
	if !filepath.IsLocal(path) || strings.IndexByte(path, 0) >= 0 {
		return "", ErrInvalidPath
	}
	for _, part := range strings.Split(filepath.ToSlash(path), "/") {
		if part == ".." || strings.EqualFold(part, ".git") {
			return "", ErrInvalidPath
		}
	}
	path = filepath.Clean(path)
	if path == "." {
		return "", ErrInvalidPath
	}
	return path, nil
}

func validateWriteContent(content string) error {
	if len(content) > maxWriteContentBytes || !utf8.ValidString(content) || strings.IndexByte(content, 0) >= 0 {
		return ErrInvalidWriteText
	}
	return nil
}
