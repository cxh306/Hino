package model

import (
	"context"
	"hino/schema"
)

type ChatModel interface {
	Generate(
		ctx context.Context,
		request schema.GenerateRequest,
	) (*schema.GenerateResponse, error)
}

type StreamingChatModel interface {
	ChatModel

	Stream(
		ctx context.Context,
		request schema.GenerateRequest,
		onTextDelta func(string) error,
	) (*schema.GenerateResponse, error)
}
