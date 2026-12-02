package openai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"hino/components/model"
	"hino/components/model/sse"
	"hino/schema"
)

const maxStreamBytes = 8 * 1024 * 1024

var (
	ErrIncompleteStream = errors.New("incomplete model stream")
	ErrStreamTooLarge   = errors.New("model stream too large")
)

var _ model.StreamingChatModel = (*OpenAIModel)(nil)

func (m *OpenAIModel) Stream(
	ctx context.Context,
	request schema.GenerateRequest,
	onTextDelta func(string) error,
) (*schema.GenerateResponse, error) {
	resp, err := m.openResponse(
		ctx,
		request,
		true,
	)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	return decodeStream(
		resp.Body,
		onTextDelta,
	)
}

func decodeStream(
	reader io.Reader,
	onTextDelta func(string) error,
) (*schema.GenerateResponse, error) {
	limited := &io.LimitedReader{
		R: reader,
		N: maxStreamBytes + 1,
	}

	parser := sse.NewParser(limited)
	aggregator := newDeltaAggregator()

	for {
		event, err := parser.Next()

		if limited.N == 0 {
			return nil, ErrStreamTooLarge
		}

		if errors.Is(err, io.EOF) {
			return nil, ErrIncompleteStream
		}

		if err != nil {
			return nil, fmt.Errorf(
				"read sse event: %w",
				err,
			)
		}

		if event.Data == "[DONE]" {
			return aggregator.Build()
		}

		var chunk chatCompletionChunk

		if err := json.Unmarshal(
			[]byte(event.Data),
			&chunk,
		); err != nil {
			return nil, fmt.Errorf(
				"%w: decode chunk: %w",
				ErrInvalidStream,
				err,
			)
		}

		if err := aggregator.Add(chunk); err != nil {
			return nil, err
		}

		if onTextDelta != nil &&
			len(chunk.Choices) > 0 {
			content := chunk.Choices[0].Delta.Content

			if content != "" {
				if err := onTextDelta(content); err != nil {
					return nil, err
				}
			}
		}
	}
}
