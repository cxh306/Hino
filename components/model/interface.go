package model

import (
	"context"

	"hino/schema"
)

type messageType interface {
	*schema.Message
}

type BaseModel[M messageType] interface {
	Generate(
		ctx context.Context,
		input []M,
		opts ...Option,
	) (M, error)

	Stream(
		ctx context.Context,
		input []M,
		opts ...Option,
	) (*schema.StreamReader[M], error)
}

type BaseChatModel = BaseModel[*schema.Message]

// Deprecated: Use ToolCallingChatModel instead.
// BindTools mutates the receiver.
// BindTools and Generate are not atomic.
type LegacyToolBindingChatModel interface {
	BaseChatModel

	BindTools(tools []*schema.ToolInfo) error
}

// ToolCallingChatModel supports non-mutating tool binding.
type ToolCallingChatModel interface {
	BaseChatModel

	// WithTools returns a new model instance
	// without modifying the receiver.
	WithTools(
		tools []*schema.ToolInfo,
	) (ToolCallingChatModel, error)
}
