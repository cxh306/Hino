package openai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"hino/components/model"
	"hino/components/model/sse"
	"hino/schema"
)

const maxStreamBytes = 8 * 1024 * 1024

var (
	ErrIncompleteStream = errors.New("incomplete model stream")
	ErrStreamTooLarge   = errors.New("model stream too large")
	ErrInvalidStream    = errors.New("invalid model stream")
)

// readChatChunks handles only SSE framing and provider decoding.
func readChatChunks(reader io.Reader, consume func(chatCompletionChunk) (bool, error)) (completed bool, err error) {
	limited := &io.LimitedReader{R: reader, N: maxStreamBytes + 1}
	parser := sse.NewParser(limited)
	for {
		event, err := parser.Next()
		if limited.N == 0 {
			return false, ErrStreamTooLarge
		}
		if errors.Is(err, io.EOF) {
			return false, ErrIncompleteStream
		}
		if err != nil {
			return false, fmt.Errorf("read sse event: %w", err)
		}
		if event.Data == "[DONE]" {
			return true, nil
		}
		var chunk chatCompletionChunk
		if err := json.Unmarshal([]byte(event.Data), &chunk); err != nil {
			return false, fmt.Errorf("%w: decode chunk: %w", ErrInvalidStream, err)
		}
		if chunk.Error != nil {
			return false, fmt.Errorf("%w: provider stream error", ErrInvalidStream)
		}
		stop, err := consume(chunk)
		if err != nil || stop {
			return false, err
		}
	}
}

func (m *OpenAIModel) Stream(ctx context.Context, input []*schema.Message, opts ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	p, err := m.request(input, opts...)
	if err != nil {
		return nil, err
	}
	child, cancel := context.WithCancel(ctx)
	resp, err := m.openPayload(child, p, true)
	if err != nil {
		cancel()
		return nil, err
	}
	sr, sw := schema.Pipe[*schema.Message](0)
	go func() {
		select {
		case <-sw.Done():
			cancel()
		case <-child.Done():
		}
	}()
	go func() {
		defer sw.Close()
		defer resp.Body.Close()
		defer cancel()
		err := decodeChatStream(resp.Body, func(msg *schema.Message) bool { return sw.Send(msg, nil) })
		if err != nil {
			if ctx.Err() != nil {
				err = ctx.Err()
			}
			sw.Send(nil, err)
		}
	}()
	return sr, nil
}

// Track wire identities and terminal state only. Message text and argument
// fragments are emitted once; schema.ConcatMessages owns their aggregation.
type callIdentity struct{ id, name string }

func decodeChatStream(r io.Reader, send func(*schema.Message) bool) error {
	identities := map[int]callIdentity{}
	var finish string
	var refusal strings.Builder
	hasContent := false
	completed, err := readChatChunks(r, func(chunk chatCompletionChunk) (bool, error) {
		msg := &schema.Message{}
		if chunk.Usage != nil {
			u := fromChatUsage(*chunk.Usage)
			msg.ResponseMeta = &schema.ResponseMeta{Usage: &u}
		}
		if len(chunk.Choices) == 0 {
			if msg.ResponseMeta != nil {
				return send(msg), nil
			}
			return false, nil
		}
		if len(chunk.Choices) != 1 || chunk.Choices[0].Index != 0 || finish != "" {
			return false, fmt.Errorf("%w: invalid choice or choice after finish", ErrInvalidStream)
		}
		c := chunk.Choices[0]
		if c.LogProbs != nil {
			if msg.ResponseMeta == nil {
				msg.ResponseMeta = &schema.ResponseMeta{}
			}
			msg.ResponseMeta.LogProbs = c.LogProbs
		}
		d := c.Delta
		if d.Role != "" && d.Role != "assistant" {
			return false, fmt.Errorf("%w: invalid role", ErrInvalidStream)
		}
		msg.Role = schema.RoleType(d.Role)
		msg.Content = d.Content
		msg.ReasoningContent = d.ReasoningContent
		hasContent = hasContent || d.Content != ""
		refusal.WriteString(d.Refusal)
		for _, tc := range d.ToolCalls {
			if tc.Index < 0 || (tc.Type != "" && tc.Type != "function") {
				return false, fmt.Errorf("%w: invalid tool index/type", ErrInvalidStream)
			}
			id := identities[tc.Index]
			if tc.ID != "" {
				if id.id != "" && id.id != tc.ID {
					return false, fmt.Errorf("%w: conflicting tool id", ErrInvalidStream)
				}
				id.id = tc.ID
			}
			if tc.Function.Name != "" {
				if id.name != "" && id.name != tc.Function.Name {
					return false, fmt.Errorf("%w: conflicting tool name", ErrInvalidStream)
				}
				id.name = tc.Function.Name
			}
			identities[tc.Index] = id
			index := tc.Index
			msg.ToolCalls = append(msg.ToolCalls, schema.ToolCall{Index: &index, ID: tc.ID, Type: "function", Function: schema.FunctionCall{Name: tc.Function.Name, Arguments: tc.Function.Arguments}})
		}
		if c.FinishReason != "" {
			finish = c.FinishReason
		}
		// Emit only data-bearing chunks. Finish reason is normalized at DONE.
		if msg.Role != "" || msg.Content != "" || msg.ReasoningContent != "" || len(msg.ToolCalls) > 0 || msg.ResponseMeta != nil {
			return send(msg), nil
		}
		return false, nil
	})
	if err != nil || !completed {
		return err
	}
	if finish == "" {
		return fmt.Errorf("%w: missing finish reason", ErrInvalidStream)
	}
	normalized := normalizeStreamFinishReason(finish, refusal.Len() > 0)
	if normalized == schema.FinishToolCalls && len(identities) == 0 {
		return fmt.Errorf("%w: missing tool calls", ErrInvalidStream)
	}
	if normalized == schema.FinishStop && len(identities) > 0 {
		return fmt.Errorf("%w: stop with tool calls", ErrInvalidStream)
	}
	ids := map[string]bool{}
	for i := 0; i < len(identities); i++ {
		identity, ok := identities[i]
		if !ok {
			return fmt.Errorf("%w: missing tool index %d", ErrInvalidStream, i)
		}
		if normalized == schema.FinishToolCalls {
			if identity.id == "" || identity.name == "" || ids[identity.id] {
				return fmt.Errorf("%w: incomplete or duplicate tool call", ErrInvalidStream)
			}
			ids[identity.id] = true
		}
	}
	if !hasContent && refusal.Len() > 0 {
		if send(&schema.Message{Content: refusal.String()}) {
			return nil
		}
	}
	send(&schema.Message{Role: schema.Assistant, ResponseMeta: &schema.ResponseMeta{FinishReason: string(normalized)}})
	return nil
}
