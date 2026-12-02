package openai

import (
	"errors"
	"fmt"
	"strings"

	"hino/schema"
)

var ErrInvalidStream = errors.New("invalid model stream")

type deltaAggregator struct {
	content      strings.Builder
	refusal      strings.Builder
	toolCalls    map[int]*toolCallBuilder
	finishReason string
	usage        schema.TokenUsage
}

type toolCallBuilder struct {
	id        string
	name      string
	arguments strings.Builder
}

func newDeltaAggregator() *deltaAggregator {
	return &deltaAggregator{
		toolCalls: make(map[int]*toolCallBuilder),
	}
}

func (a *deltaAggregator) Add(
	chunk chatCompletionChunk,
) error {
	// Usage 是整个请求的统计，而不是增量。
	if chunk.Usage != nil {
		a.usage = fromChatUsage(*chunk.Usage)
	}

	// 允许 Usage-only Chunk。
	if len(chunk.Choices) == 0 {
		return nil
	}

	// 当前只支持一个 Choice。
	if len(chunk.Choices) != 1 ||
		chunk.Choices[0].Index != 0 {
		return fmt.Errorf(
			"%w: expected choice index 0",
			ErrInvalidStream,
		)
	}

	if a.finishReason != "" {
		return fmt.Errorf(
			"%w: choice received after finish",
			ErrInvalidStream,
		)
	}

	choice := chunk.Choices[0]
	delta := choice.Delta

	if delta.Role != "" && delta.Role != "assistant" {
		return fmt.Errorf(
			"%w: unexpected role %q",
			ErrInvalidStream,
			delta.Role,
		)
	}

	a.content.WriteString(delta.Content)
	a.refusal.WriteString(delta.Refusal)

	for _, call := range delta.ToolCalls {
		if err := a.addToolCall(call); err != nil {
			return err
		}
	}

	if choice.FinishReason != "" {
		a.finishReason = choice.FinishReason
	}

	return nil
}

func (a *deltaAggregator) addToolCall(
	delta chatToolDelta,
) error {
	if delta.Index < 0 {
		return fmt.Errorf(
			"%w: negative tool call index",
			ErrInvalidStream,
		)
	}

	if delta.Type != "" && delta.Type != "function" {
		return fmt.Errorf(
			"%w: unsupported tool type %q",
			ErrInvalidStream,
			delta.Type,
		)
	}

	builder, exists := a.toolCalls[delta.Index]
	if !exists {
		builder = &toolCallBuilder{}
		a.toolCalls[delta.Index] = builder
	}

	if delta.ID != "" {
		if builder.id != "" && builder.id != delta.ID {
			return fmt.Errorf(
				"%w: conflicting tool call id",
				ErrInvalidStream,
			)
		}

		builder.id = delta.ID
	}

	if delta.Function.Name != "" {
		if builder.name != "" &&
			builder.name != delta.Function.Name {
			return fmt.Errorf(
				"%w: conflicting tool name",
				ErrInvalidStream,
			)
		}

		builder.name = delta.Function.Name
	}

	builder.arguments.WriteString(
		delta.Function.Arguments,
	)

	return nil
}

func (a *deltaAggregator) Build() (
	*schema.GenerateResponse,
	error,
) {
	if a.finishReason == "" {
		return nil, fmt.Errorf(
			"%w: missing finish reason",
			ErrInvalidStream,
		)
	}

	finishReason := normalizeStreamFinishReason(a.finishReason, a.refusal.Len() > 0)

	content := a.content.String()

	if content == "" && a.refusal.Len() > 0 {
		content = a.refusal.String()
	}

	message := schema.AssistantMessage(content)

	// 按 Index 顺序构造 ToolCalls。
	for i := 0; i < len(a.toolCalls); i++ {
		builder, exists := a.toolCalls[i]
		if !exists {
			return nil, fmt.Errorf(
				"%w: missing tool call index %d",
				ErrInvalidStream,
				i,
			)
		}

		if finishReason == schema.FinishToolCalls {
			if builder.id == "" || builder.name == "" {
				return nil, fmt.Errorf(
					"%w: incomplete tool call at index %d",
					ErrInvalidStream,
					i,
				)
			}
		}

		message.ToolCalls = append(
			message.ToolCalls,
			schema.ToolCall{
				ID:        builder.id,
				Name:      builder.name,
				Arguments: builder.arguments.String(),
			},
		)
	}

	return &schema.GenerateResponse{
		Message:      message,
		FinishReason: finishReason,
		Usage:        a.usage,
	}, nil
}
