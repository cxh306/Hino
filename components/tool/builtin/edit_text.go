package builtin

import (
	"bytes"
	"strings"
	"unicode/utf8"
)

const maxEditTextBytes = 64 * 1024

const (
	ErrInvalidEditText builtinError = "invalid edit text; old_string must be nonempty and both strings must be valid UTF-8 without NUL, at most 64 KiB each"
	ErrEditNotFound    builtinError = "old_string not found; read the current file and retry with exact text"
	ErrEditAmbiguous   builtinError = "old_string occurs more than once; include more surrounding context and retry"
	ErrEditNoChange    builtinError = "old_string and new_string are identical"
	ErrEditSymlink     builtinError = "writing symbolic links or paths through symbolic links is not supported"
	ErrEditChanged     builtinError = "file changed during edit; read the current file and retry"
)

func validateEditText(old, replacement string) error {
	if old == "" || len(old) > maxEditTextBytes || len(replacement) > maxEditTextBytes || !utf8.ValidString(old) || !utf8.ValidString(replacement) || strings.IndexByte(old, 0) >= 0 || strings.IndexByte(replacement, 0) >= 0 {
		return ErrInvalidEditText
	}
	if old == replacement {
		return ErrEditNoChange
	}
	return nil
}

// replaceUnique counts overlapping occurrences as ambiguous and preserves all other bytes.
func replaceUnique(data []byte, old, replacement string, limit int) ([]byte, error) {
	if err := validateEditText(old, replacement); err != nil {
		return nil, err
	}
	if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return nil, ErrInvalidText
	}
	needle := []byte(old)
	at := bytes.Index(data, needle)
	if at < 0 {
		return nil, ErrEditNotFound
	}
	if bytes.Contains(data[at+1:], needle) {
		return nil, ErrEditAmbiguous
	}
	size := len(data) - len(old) + len(replacement)
	if size > limit {
		return nil, ErrFileTooLarge
	}
	result := make([]byte, 0, size)
	result = append(result, data[:at]...)
	result = append(result, replacement...)
	result = append(result, data[at+len(old):]...)
	return result, nil
}
