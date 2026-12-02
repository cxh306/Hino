package sse

import (
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"
	"testing/iotest"
)

func TestParserEvents(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  []string
	}{
		{
			name:  "single_event",
			input: "data: hello\n\n",
			want:  []string{"hello"},
		},
		{
			name: "multiple_events",
			input: "data: hello\n\n" +
				"data: world\n\n",
			want: []string{"hello", "world"},
		},
		{
			name: "multiline_data",
			input: "data: hello\n" +
				"data: world\n\n",
			want: []string{"hello\nworld"},
		},
		{
			name: "comments_and_other_fields",
			input: ": heartbeat\n" +
				"id: 123\n" +
				"event: message\n" +
				"retry: 1000\n" +
				"data: hello\n\n",
			want: []string{"hello"},
		},
		{
			name:  "empty_lines",
			input: "\n\n\n",
		},
		{
			name:  "empty_data",
			input: "data:\n\n",
			want:  []string{""},
		},
		{
			name:  "data_without_colon",
			input: "data\n\n",
			want:  []string{""},
		},
		{
			name:  "multiple_empty_data",
			input: "data:\ndata:\n\n",
			want:  []string{"\n"},
		},
		{
			name:  "preserve_whitespace",
			input: "data:  hello  \n\n",
			want:  []string{" hello  "},
		},
		{
			name:  "data_without_space",
			input: "data:hello\n\n",
			want:  []string{"hello"},
		},
		{
			name:  "data_contains_colon",
			input: "data: hello:world\n\n",
			want:  []string{"hello:world"},
		},
		{
			name:  "crlf",
			input: "data: hello\r\n\r\n",
			want:  []string{"hello"},
		},
		{
			name:  "done_marker",
			input: "data: [DONE]\n\n",
			want:  []string{"[DONE]"},
		},
		{
			name:  "incomplete_event",
			input: "data: hello\n",
		},
		{
			name: "complete_then_incomplete",
			input: "data: hello\n\n" +
				"data: world\n",
			want: []string{"hello"},
		},
		{
			name: "json_data",
			input: `data: {"content":"hello"}` +
				"\n\n",
			want: []string{
				`{"content":"hello"}`,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			parser := NewParser(
				strings.NewReader(tt.input),
			)

			var got []string

			for {
				event, err := parser.Next()

				if errors.Is(err, io.EOF) {
					break
				}

				if err != nil {
					t.Fatal(err)
				}

				got = append(got, event.Data)
			}

			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf(
					"got=%q, want=%q",
					got,
					tt.want,
				)
			}
		})
	}
}

// 模拟底层网络将数据拆分为多个非常小的读取片段。
func TestParserFragmentedReader(t *testing.T) {
	input := "data: 你好，Agent\n\n" +
		"data: [DONE]\n\n"

	reader := iotest.OneByteReader(
		strings.NewReader(input),
	)

	parser := NewParser(reader)

	for _, want := range []string{
		"你好，Agent",
		"[DONE]",
	} {
		event, err := parser.Next()
		if err != nil {
			t.Fatal(err)
		}

		if event.Data != want {
			t.Fatalf(
				"got=%q, want=%q",
				event.Data,
				want,
			)
		}
	}

	_, err := parser.Next()

	if !errors.Is(err, io.EOF) {
		t.Fatalf("expected EOF, got %v", err)
	}
}

// 验证 Scanner 能够处理超过默认 64 KiB 的数据行。
func TestParserLargeLine(t *testing.T) {
	want := strings.Repeat("x", 128*1024)

	parser := NewParser(
		strings.NewReader("data: " + want + "\n\n"),
	)

	event, err := parser.Next()
	if err != nil {
		t.Fatal(err)
	}

	if event.Data != want {
		t.Fatal("large data line was corrupted")
	}
}

// 验证单行大小限制。
func TestParserLineTooLarge(t *testing.T) {
	input := "data: " +
		strings.Repeat("x", maxLineSize+1) +
		"\n\n"

	parser := NewParser(
		strings.NewReader(input),
	)

	_, err := parser.Next()

	if err == nil || errors.Is(err, io.EOF) {
		t.Fatalf("expected scanner size error, got %v", err)
	}
}

// 每行均未超限，但多行拼接后的 Event 超限。
func TestParserEventTooLarge(t *testing.T) {
	line := "data: " +
		strings.Repeat("x", 256*1024) +
		"\n"

	input := strings.Repeat(line, 17) +
		"\n" +
		"data: next event\n\n"

	parser := NewParser(
		strings.NewReader(input),
	)

	_, err := parser.Next()

	if !errors.Is(err, ErrEventTooLarge) {
		t.Fatalf("unexpected error: %v", err)
	}

	// 终止错误发生后，不再继续读取。
	_, err = parser.Next()

	if !errors.Is(err, ErrEventTooLarge) {
		t.Fatalf("parser resumed after error: %v", err)
	}
}

// 验证底层读取错误能够原样传播。
func TestParserReadError(t *testing.T) {
	readErr := errors.New("connection reset")

	reader := io.MultiReader(
		strings.NewReader("data: hello\n\n"),
		iotest.ErrReader(readErr),
	)

	parser := NewParser(reader)

	event, err := parser.Next()
	if err != nil {
		t.Fatal(err)
	}

	if event.Data != "hello" {
		t.Fatal("unexpected event")
	}

	_, err = parser.Next()

	if !errors.Is(err, readErr) {
		t.Fatalf(
			"got=%v, want=%v",
			err,
			readErr,
		)
	}
}
