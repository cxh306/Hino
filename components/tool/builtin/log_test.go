package builtin

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"hino/components/structured"
)

func TestTailLines(t *testing.T) {
	tests := []struct {
		name      string
		content   string
		n         int
		want      string
		wantLines int
	}{
		{"normal", "a\nb\nc", 2, "b\nc", 2},
		{"trailing_newline", "a\nb\nc\n", 2, "b\nc", 2},
		{"less_than_n", "a\nb", 10, "a\nb", 2},
		{"empty", "", 3, "", 0},
		{"zero", "a\nb", 0, "", 0},
		{"negative", "a\nb", -1, "", 0},
		{"single_line", "a", 1, "a", 1},
		{"crlf", "a\r\nb\r\n", 1, "b", 1},
		{"blank_line", "a\n\nb\n", 2, "\nb", 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, lines := tailLines(tt.content, tt.n)

			if got != tt.want || lines != tt.wantLines {
				t.Fatalf(
					"got=(%q,%d), want=(%q,%d)",
					got, lines, tt.want, tt.wantLines,
				)
			}
		})
	}
}

func TestReadLog(t *testing.T) {
	root := t.TempDir()

	writeTestFile(
		t,
		root,
		"server.log",
		[]byte("INFO start\nWARN retry\nERROR failed\n"),
	)

	logTool, err := NewReadLogTool(
		structured.NewSchemaRegistry(),
		root,
	)
	if err != nil {
		t.Fatal(err)
	}

	raw, err := logTool.InvokableRun(
		context.Background(),
		`{"path":"server.log","lines":2}`,
	)
	if err != nil {
		t.Fatal(err)
	}

	var got ReadLogOutput

	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatal(err)
	}

	if got.Path != "server.log" ||
		got.Lines != 2 ||
		got.Content != "WARN retry\nERROR failed" {
		t.Fatalf("unexpected result: %+v", got)
	}
}

func TestReadLogTooLarge(t *testing.T) {
	root := t.TempDir()

	writeTestFile(
		t,
		root,
		"large.log",
		[]byte(strings.Repeat("x", maxLogBytes+1)),
	)

	logTool, err := NewReadLogTool(
		structured.NewSchemaRegistry(),
		root,
	)
	if err != nil {
		t.Fatal(err)
	}

	_, err = logTool.InvokableRun(
		context.Background(),
		`{"path":"large.log","lines":1}`,
	)

	if !errors.Is(err, ErrFileTooLarge) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestReadLogOutputTooLarge(t *testing.T) {
	root := t.TempDir()

	writeTestFile(
		t,
		root,
		"server.log",
		[]byte(strings.Repeat("x", maxLogOutput+1)),
	)

	logTool, err := NewReadLogTool(
		structured.NewSchemaRegistry(),
		root,
	)
	if err != nil {
		t.Fatal(err)
	}

	_, err = logTool.InvokableRun(
		context.Background(),
		`{"path":"server.log","lines":1}`,
	)

	if !errors.Is(err, ErrLogOutputTooLarge) {
		t.Fatalf("unexpected error: %v", err)
	}
}
