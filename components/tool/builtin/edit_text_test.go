package builtin

import (
	"errors"
	"strings"
	"testing"
)

func TestReplaceUnique(t *testing.T) {
	for _, tc := range []struct {
		name, data, old, replacement, want string
		limit                              int
		err                                error
	}{
		{"exact", "alpha beta gamma", "beta", "B", "alpha B gamma", 100, nil},
		{"delete", "hello world", " world", "", "hello", 100, nil},
		{"crlf unicode", "一\r\n二\r\n三", "二\r\n", "四\r\n", "一\r\n四\r\n三", 100, nil},
		{"missing", "abc", "z", "q", "", 100, ErrEditNotFound},
		{"duplicate", "abc abc", "abc", "x", "", 100, ErrEditAmbiguous},
		{"overlap", "aaa", "aa", "x", "", 100, ErrEditAmbiguous},
		{"empty old", "abc", "", "x", "", 100, ErrInvalidEditText},
		{"same", "abc", "abc", "abc", "", 100, ErrEditNoChange},
		{"invalid data", "a\x00b", "a", "c", "", 100, ErrInvalidText},
		{"invalid utf8", "abc", "a", "\xff", "", 100, ErrInvalidEditText},
		{"nul replacement", "abc", "a", "\x00", "", 100, ErrInvalidEditText},
		{"input limit", "abc", "a", strings.Repeat("x", maxEditTextBytes+1), "", 100, ErrInvalidEditText},
		{"output limit", "abc", "a", "xx", "", 3, ErrFileTooLarge},
		{"output exact limit", "abc", "a", "xx", "xxbc", 4, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := replaceUnique([]byte(tc.data), tc.old, tc.replacement, tc.limit)
			if !errors.Is(err, tc.err) || string(got) != tc.want {
				t.Fatalf("got %q err %v", got, err)
			}
		})
	}
}
