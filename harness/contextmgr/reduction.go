package contextmgr

import (
	"slices"
	"unicode/utf8"

	"hino/schema"
)

const TruncationMarker = "\n...[TRUNCATED]...\n"

// ReduceToolContent 使用 Head + Tail 策略限制工具结果长度。
// maxRunes <= 0 表示不启用压缩。
func ReduceToolContent(
	content string,
	maxRunes int,
) string {
	if maxRunes <= 0 ||
		utf8.RuneCountInString(content) <= maxRunes {
		return content
	}

	runes := []rune(content)

	marker := TruncationMarker
	markerSize := utf8.RuneCountInString(marker)

	// 极小预算使用简短的截断标记。
	if maxRunes < markerSize {
		marker = "…"
		markerSize = 1
	}

	available := maxRunes - markerSize

	headSize := available / 2
	tailSize := available - headSize

	return string(runes[:headSize]) +
		marker +
		string(runes[len(runes)-tailSize:])
}

// ReduceToolResults 返回独立的工具结果切片，
// 不修改原始执行证据。
func ReduceToolResults(
	results []schema.ToolResult,
	maxRunes int,
) []schema.ToolResult {
	reduced := slices.Clone(results)

	for i := range reduced {
		reduced[i].Content = ReduceToolContent(
			reduced[i].Content,
			maxRunes,
		)
	}

	return reduced
}
