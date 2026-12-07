package contextmgr

import (
	"strings"
	"testing"
	"unicode/utf8"

	"hino/schema"
)

func TestReduceToolContent(t *testing.T) {
	content := strings.Repeat("A", 100) +
		strings.Repeat("B", 100)

	reduced := ReduceToolContent(content, 40)

	if utf8.RuneCountInString(reduced) != 40 {
		t.Fatal("incorrect reduced length")
	}

	if !strings.Contains(reduced, TruncationMarker) {
		t.Fatal("missing truncation marker")
	}

	if !strings.HasPrefix(reduced, "AAA") {
		t.Fatal("head content was lost")
	}

	if !strings.HasSuffix(reduced, "BBB") {
		t.Fatal("tail content was lost")
	}
}

func TestReduceToolContentUnchanged(t *testing.T) {
	tests := []struct {
		name    string
		content string
		limit   int
	}{
		{"empty", "", 10},
		{"disabled", "port=8080", 0},
		{"negative", "port=8080", -1},
		{"short", "port=8080", 100},
		{"exact", "服务启动失败", 6},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ReduceToolContent(
				tt.content,
				tt.limit,
			)

			if got != tt.content {
				t.Fatalf(
					"got %q, want %q",
					got,
					tt.content,
				)
			}
		})
	}
}

func TestReduceToolContentUnicode(t *testing.T) {
	content := strings.Repeat(
		"服务启动失败",
		100,
	)

	reduced := ReduceToolContent(content, 50)

	if !utf8.ValidString(reduced) {
		t.Fatal("invalid UTF-8")
	}

	if utf8.RuneCountInString(reduced) != 50 {
		t.Fatal("incorrect rune count")
	}

	if !strings.Contains(reduced, TruncationMarker) {
		t.Fatal("missing truncation marker")
	}
}

func TestReduceToolContentTinyLimit(t *testing.T) {
	content := strings.Repeat("日志", 100)

	for limit := 1; limit <= 20; limit++ {
		reduced := ReduceToolContent(content, limit)

		if !utf8.ValidString(reduced) {
			t.Fatalf("invalid UTF-8: limit=%d", limit)
		}

		if utf8.RuneCountInString(reduced) != limit {
			t.Fatalf("incorrect length: limit=%d", limit)
		}

		if !strings.Contains(reduced, TruncationMarker) &&
			!strings.Contains(reduced, "…") {
			t.Fatal("missing truncation marker")
		}
	}
}

func TestReduceToolResults(t *testing.T) {
	original := []schema.ToolResult{
		{
			CallID:  "call_001",
			Name:    "read_log",
			Content: strings.Repeat("日志", 100),
		},
		{
			CallID:  "call_002",
			Name:    "read_config",
			Content: strings.Repeat("错误", 100),
			IsError: true,
		},
		{
			CallID:  "call_003",
			Name:    "query_port",
			Content: "port=8080",
		},
	}

	reduced := ReduceToolResults(original, 50)

	if len(reduced) != len(original) {
		t.Fatal("result count changed")
	}

	for i, result := range reduced {
		if result.CallID != original[i].CallID ||
			result.Name != original[i].Name ||
			result.IsError != original[i].IsError {
			t.Fatalf("metadata changed at index %d", i)
		}

		if utf8.RuneCountInString(result.Content) > 50 {
			t.Fatal("content exceeded limit")
		}
	}

	if reduced[2].Content != original[2].Content {
		t.Fatal("short content was changed")
	}

	if original[0].Content != strings.Repeat("日志", 100) {
		t.Fatal("original evidence was modified")
	}

	reduced[0].Content = "changed"

	if original[0].Content == "changed" {
		t.Fatal("results share the original slice")
	}
}

func TestReduceToolResultsDisabled(t *testing.T) {
	original := []schema.ToolResult{
		{
			CallID:  "call_001",
			Content: strings.Repeat("A", 1000),
		},
	}

	reduced := ReduceToolResults(original, 0)

	if reduced[0] != original[0] {
		t.Fatal("disabled reduction changed result")
	}

	reduced[0].Content = "changed"

	if original[0].Content == "changed" {
		t.Fatal("original result was modified")
	}
}

func TestReduceToolResultsNil(t *testing.T) {
	if ReduceToolResults(nil, 100) != nil {
		t.Fatal("expected nil results")
	}
}

func TestReduceToolResultsConcurrent(t *testing.T) {
	content := strings.Repeat("日志", 1000)

	results := []schema.ToolResult{
		{
			CallID:  "call_001",
			Content: content,
		},
	}

	for i := 0; i < 20; i++ {
		t.Run("reduce", func(t *testing.T) {
			t.Parallel()

			reduced := ReduceToolResults(results, 100)

			if utf8.RuneCountInString(
				reduced[0].Content,
			) != 100 {
				t.Fatal("incorrect content length")
			}

			if results[0].Content != content {
				t.Fatal("original content was modified")
			}
		})
	}
}
