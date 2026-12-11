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

// LegacyToolBindingChatModel is temporarily named
// to avoid conflicting with Hino's existing ChatModel.
//
// Deprecated: Use ToolCallingChatModel instead.
type LegacyToolBindingChatModel interface {
	BaseChatModel

	BindTools(tools []*schema.ToolInfo) error
}

type ToolCallingChatModel interface {
	BaseChatModel

	WithTools(
		tools []*schema.ToolInfo,
	) (ToolCallingChatModel, error)
}
