package tool

import (
	"context"
	"hino/schema"
)

type Tool interface {
	Info() schema.ToolInfo

	Execute(
		ctx context.Context,
		arguments string,
	) (string, error)
}
