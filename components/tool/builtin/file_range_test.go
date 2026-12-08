package builtin

import (
	"errors"
	"strings"
	"testing"
)

func TestSelectFileLines(t *testing.T) {
	cases := []struct {
		name, content string
		start, end    int
		want          ReadFileOutput
		err           error
	}{
		{"inclusive", "a\nb\nc\n", 2, 2, ReadFileOutput{StartLine: 2, EndLine: 2, TotalLines: 3, HasMore: true, Content: "b\n"}, nil},
		{"crlf", "a\r\n\r\n中文", 2, 3, ReadFileOutput{StartLine: 2, EndLine: 3, TotalLines: 3, Content: "\r\n中文"}, nil},
		{"empty", "", 0, 0, ReadFileOutput{}, nil},
		{"blank line", "\n", 0, 0, ReadFileOutput{StartLine: 1, EndLine: 1, TotalLines: 1, Content: "\n"}, nil},
		{"clamp", "a\nb", 2, 10, ReadFileOutput{StartLine: 2, EndLine: 2, TotalLines: 2, Content: "b"}, nil},
		{"default page", strings.Repeat("x\n", 201), 0, 0, ReadFileOutput{StartLine: 1, EndLine: 200, TotalLines: 201, HasMore: true, Content: strings.Repeat("x\n", 200)}, nil},
		{"next page", strings.Repeat("x\n", 201), 201, 0, ReadFileOutput{StartLine: 201, EndLine: 201, TotalLines: 201, Content: "x\n"}, nil},
		{"past EOF", "a", 2, 0, ReadFileOutput{}, ErrLineOutOfRange},
		{"empty past EOF", "", 2, 0, ReadFileOutput{}, ErrLineOutOfRange},
		{"reversed", "a", 2, 1, ReadFileOutput{}, ErrInvalidLineRange},
		{"negative", "a", -1, 0, ReadFileOutput{}, ErrInvalidLineRange},
		{"too many lines", "a", 1, 201, ReadFileOutput{}, ErrInvalidLineRange},
		{"size boundary", strings.Repeat("x", maxReadFileOutput), 1, 1, ReadFileOutput{StartLine: 1, EndLine: 1, TotalLines: 1, Content: strings.Repeat("x", maxReadFileOutput)}, nil},
		{"oversized line", strings.Repeat("x", maxReadFileOutput+1), 1, 1, ReadFileOutput{}, ErrReadFileOutputTooLarge},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := selectFileLines([]byte(tc.content), tc.start, tc.end)
			if !errors.Is(err, tc.err) || got != tc.want {
				t.Fatalf("got range %d-%d, total %d, content length %d, error %v; want range %d-%d, total %d, content length %d, error %v", got.StartLine, got.EndLine, got.TotalLines, len(got.Content), err, tc.want.StartLine, tc.want.EndLine, tc.want.TotalLines, len(tc.want.Content), tc.err)
			}
		})
	}
}
