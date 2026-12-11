package prompt

import (
	"context"
	"fmt"
	"hino/schema"
	"slices"
)

type DefaultChatTemplate struct {
	templates  []schema.MessagesTemplate
	formatType schema.FormatType
}

var _ ChatTemplate = (*DefaultChatTemplate)(nil)

func FromMessages(formatType schema.FormatType, templates ...schema.MessagesTemplate) *DefaultChatTemplate {
	return &DefaultChatTemplate{templates: slices.Clone(templates), formatType: formatType}
}
func (t *DefaultChatTemplate) GetType() string { return "Default" }
func (t *DefaultChatTemplate) Format(ctx context.Context, vs map[string]any, _ ...Option) ([]*schema.Message, error) {
	var result []*schema.Message
	for i, m := range t.templates {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if m == nil {
			return nil, fmt.Errorf("nil template at %d", i)
		}
		msgs, err := m.Format(ctx, vs, t.formatType)
		if err != nil {
			return nil, fmt.Errorf("format template %d: %w", i, err)
		}
		result = append(result, msgs...)
	}
	return result, nil
}
