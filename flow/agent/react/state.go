package react

import (
	"context"

	"hino/compose"
	"hino/schema"
)

type reactState struct{ Messages []*schema.Message }
type MessageModifier func(context.Context, []*schema.Message) []*schema.Message

func newReactState(ctx context.Context) *reactState { return &reactState{} }
func modelPreHandler(ctx context.Context, input []*schema.Message, state *reactState) ([]*schema.Message, error) {
	state.Messages = append(state.Messages, input...)
	return state.Messages, nil
}
func toolsPreHandler(ctx context.Context, input *schema.Message, state *reactState) (*schema.Message, error) {
	state.Messages = append(state.Messages, input)
	return input, nil
}
func newModelPreHandler(modifier MessageModifier) compose.StatePreHandler[[]*schema.Message, *reactState] {
	if modifier == nil {
		return modelPreHandler
	}
	return func(ctx context.Context, input []*schema.Message, state *reactState) ([]*schema.Message, error) {
		messages, err := modelPreHandler(ctx, input, state)
		if err != nil {
			return nil, err
		}
		copied := make([]*schema.Message, len(messages))
		for i, msg := range messages {
			copied[i] = msg.Clone()
		}
		return modifier(ctx, copied), nil
	}
}
