package tool

import (
	"context"
	"hino/schema"
)

type Tool interface {
	Info() schema.ToolInfo

	// ErrInvalidArguments must denote rejection before any side effect.
	// Other errors from a non-read tool may leave its outcome unknown.
	Execute(
		ctx context.Context,
		arguments string,
	) (string, error)
}
