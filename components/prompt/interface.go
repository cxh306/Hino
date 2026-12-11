package prompt

import (
	"context"
	"hino/schema"
)

type ChatTemplate interface {
	Format(context.Context, map[string]any, ...Option) ([]*schema.Message, error)
}
