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
