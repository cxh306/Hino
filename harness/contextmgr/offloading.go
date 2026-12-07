package contextmgr

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"unicode/utf8"

	"hino/harness/artifact"
	"hino/schema"
)

const MinOffloadRunes = artifact.MinResultRunes

var ErrInvalidOffloadConfig = errors.New("invalid artifact offloading configuration")

// OffloadToolResult 保存完整证据，再返回带引用的轻量结果。
// 失败时返回原始 result，不丢失证据。
func OffloadToolResult(ctx context.Context, store artifact.Store, result schema.ToolResult, maxRunes int) (schema.ToolResult, error) {
	if store == nil || maxRunes < MinOffloadRunes {
		return result, ErrInvalidOffloadConfig
	}
	if result.ArtifactID != "" {
		return result, nil
	}
	n := utf8.RuneCountInString(result.Content)
	if n <= maxRunes {
		return result, nil
	}
	if result.Name == artifact.ReadToolName {
		// 失败的工具结果是普通错误文本；成功结果必须保持 JSON 完整。
		if result.IsError {
			result.Content = ReduceToolContent(result.Content, maxRunes)
			return result, nil
		}
		return result, fmt.Errorf("%w: artifact page exceeds result limit", ErrInvalidOffloadConfig)
	}
	ref, err := store.Save(ctx, result.Content)
	if err != nil {
		return result, fmt.Errorf("save tool result: %w", err)
	}
	header := fmt.Sprintf("[TOOL RESULT OFFLOADED]\nArtifact ID: %s\nOriginal runes: %d\nUse read_artifact with artifact_id, offset and limit to retrieve omitted content.\nPreview:\n", ref.ID, n)
	available := maxRunes - utf8.RuneCountInString(header)
	if available < 1 {
		return result, ErrInvalidOffloadConfig
	}
	result.Content = header + ReduceToolContent(result.Content, available)
	result.ArtifactID = ref.ID
	result.OriginalRunes = n
	return result, nil
}

func OffloadToolResults(ctx context.Context, store artifact.Store, results []schema.ToolResult, maxRunes int) ([]schema.ToolResult, error) {
	out := slices.Clone(results)
	for i, result := range out {
		value, err := OffloadToolResult(ctx, store, result, maxRunes)
		if err != nil {
			return out, err
		}
		out[i] = value
	}
	return out, nil
}
