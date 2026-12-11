package schema

import (
	"fmt"
	"hino/internal"
	"io"
	"maps"
	"sort"
	"strings"
)

func init() {
	internal.RegisterStreamChunkConcatFunc(
		ConcatMessages,
	)

	internal.RegisterStreamChunkConcatFunc(
		ConcatMessageArray,
	)
}

func ConcatMessages(
	msgs []*Message,
) (*Message, error) {
	result := &Message{}

	var content strings.Builder
	var reasoning strings.Builder
	var toolCalls []ToolCall
	var extras []map[string]any

	for i, msg := range msgs {
		if msg == nil {
			return nil, fmt.Errorf(
				"nil message at index %d", i,
			)
		}

		if err := mergeIdentity(
			&result.Role, msg.Role, "role",
		); err != nil {
			return nil, err
		}

		if err := mergeIdentity(
			&result.Name, msg.Name, "name",
		); err != nil {
			return nil, err
		}

		if err := mergeIdentity(
			&result.ToolCallID,
			msg.ToolCallID,
			"tool call id",
		); err != nil {
			return nil, err
		}

		if err := mergeIdentity(
			&result.ToolName,
			msg.ToolName,
			"tool name",
		); err != nil {
			return nil, err
		}

		content.WriteString(msg.Content)

		reasoning.WriteString(
			msg.ReasoningContent,
		)

		toolCalls = append(
			toolCalls,
			msg.ToolCalls...,
		)

		if len(msg.Extra) > 0 {
			extras = append(extras, msg.Extra)
		}

		mergeResponseMeta(
			&result.ResponseMeta,
			msg.ResponseMeta,
		)

		result.IsError =
			result.IsError || msg.IsError
	}

	result.Content = content.String()
	result.ReasoningContent = reasoning.String()

	var err error

	if len(toolCalls) > 0 {
		result.ToolCalls, err =
			concatToolCalls(toolCalls)

		if err != nil {
			return nil, err
		}
	}

	result.Extra, err = concatExtra(extras)

	if err != nil {
		return nil, fmt.Errorf(
			"concat message extra: %w", err,
		)
	}

	return result, nil
}

func concatToolCalls(
	chunks []ToolCall,
) ([]ToolCall, error) {
	var result []ToolCall

	groups := make(map[int][]int)

	// 1. Group by Index.
	for i, chunk := range chunks {
		if chunk.Index == nil {
			result = append(result, chunk)
			continue
		}

		index := *chunk.Index

		groups[index] = append(
			groups[index], i,
		)
	}

	// 2. Merge each group.
	for index, positions := range groups {
		idx := index

		call := ToolCall{
			Index: &idx,
		}

		var args strings.Builder
		var legacyArgs strings.Builder
		var extras []map[string]any

		for _, pos := range positions {
			chunk := chunks[pos]

			if err := mergeIdentity(
				&call.ID, chunk.ID, "tool id",
			); err != nil {
				return nil, err
			}

			if err := mergeIdentity(
				&call.Type, chunk.Type, "tool type",
			); err != nil {
				return nil, err
			}

			if err := mergeIdentity(
				&call.Function.Name,
				chunk.Function.Name,
				"function name",
			); err != nil {
				return nil, err
			}

			args.WriteString(
				chunk.Function.Arguments,
			)

			// Hino legacy compatibility.
			if err := mergeIdentity(
				&call.Name,
				chunk.Name,
				"legacy tool name",
			); err != nil {
				return nil, err
			}

			legacyArgs.WriteString(
				chunk.Arguments,
			)

			if len(chunk.Extra) > 0 {
				extras = append(
					extras, chunk.Extra,
				)
			}
		}

		call.Function.Arguments = args.String()
		call.Arguments = legacyArgs.String()

		extra, err := concatExtra(extras)

		if err != nil {
			return nil, fmt.Errorf(
				"concat tool call extra: %w", err,
			)
		}

		call.Extra = extra

		result = append(result, call)
	}

	// 3. Restore deterministic ordering.
	sort.SliceStable(result, func(i, j int) bool {
		a := result[i].Index
		b := result[j].Index

		if a == nil {
			return b != nil
		}

		if b == nil {
			return false
		}

		return *a < *b
	})

	return result, nil
}

func buildConcatGenericArray[T any](
	concat func([]*T) (*T, error),
) func([][]*T) ([]*T, error) {
	return func(chunks [][]*T) ([]*T, error) {
		if len(chunks) == 0 {
			return nil, nil
		}

		size := len(chunks[0])

		groups := make([][]*T, size)
		result := make([]*T, size)

		// 1. Group items by array position.
		for _, chunk := range chunks {
			if len(chunk) != size {
				return nil, fmt.Errorf(
					"unexpected array length: %d, want %d",
					len(chunk), size,
				)
			}

			for i, item := range chunk {
				if item != nil {
					groups[i] = append(
						groups[i], item,
					)
				}
			}
		}

		// 2. Merge each position.
		for i, group := range groups {
			switch len(group) {
			case 0:
				result[i] = nil

			case 1:
				result[i] = group[0]

			default:
				merged, err := concat(group)

				if err != nil {
					return nil, err
				}

				result[i] = merged
			}
		}

		return result, nil
	}
}

func ConcatMessageArray(
	chunks [][]*Message,
) ([]*Message, error) {
	return buildConcatGenericArray[Message](
		ConcatMessages,
	)(chunks)
}

// ============================
// Helpers
// ============================

func mergeIdentity[T ~string](
	dst *T,
	src T,
	field string,
) error {
	if src == "" {
		return nil
	}

	if *dst == "" {
		*dst = src
		return nil
	}

	if *dst != src {
		return fmt.Errorf(
			"conflicting %s: %q != %q",
			field, *dst, src,
		)
	}

	return nil
}

func concatExtra(
	extras []map[string]any,
) (map[string]any, error) {
	switch len(extras) {
	case 0:
		return nil, nil
	case 1:
		return maps.Clone(extras[0]), nil
	default:
		return internal.ConcatItems(extras)
	}
}

func mergeResponseMeta(
	dst **ResponseMeta,
	src *ResponseMeta,
) {
	if src == nil {
		return
	}

	if *dst == nil {
		*dst = &ResponseMeta{}
	}

	target := *dst

	if src.FinishReason != "" {
		target.FinishReason = src.FinishReason
	}

	if src.Usage != nil {
		if target.Usage == nil {
			target.Usage = &TokenUsage{}
		}

		mergeTokenUsage(
			target.Usage,
			src.Usage,
		)
	}

	if src.LogProbs != nil {
		if target.LogProbs == nil {
			target.LogProbs = &LogProbs{}
		}

		target.LogProbs.Content = append(
			target.LogProbs.Content,
			src.LogProbs.Content...,
		)
	}
}

func mergeTokenUsage(dst, src *TokenUsage) {
	dst.InputTokens = max(
		dst.InputTokens, src.InputTokens,
	)

	dst.OutputTokens = max(
		dst.OutputTokens, src.OutputTokens,
	)

	dst.CacheReadTokens = max(
		dst.CacheReadTokens, src.CacheReadTokens,
	)

	dst.CacheWriteTokens = max(
		dst.CacheWriteTokens, src.CacheWriteTokens,
	)

	dst.ReasoningTokens = max(
		dst.ReasoningTokens, src.ReasoningTokens,
	)
}

func ConcatMessageStream(
	sr *StreamReader[*Message],
) (*Message, error) {
	defer sr.Close()
	var msgs []*Message
	for {
		msg, err := sr.Recv()
		if err == io.EOF {
			break
		}

		if err != nil {
			return nil, err
		}

		msgs = append(msgs, msg)
	}

	return ConcatMessages(msgs)
}
