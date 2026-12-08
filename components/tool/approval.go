package tool

import (
	"context"

	"hino/schema"
)

// ApprovalFunc is supplied by the trusted host. True authorizes this exact
// invocation only. Implementations must observe ctx and serialize prompts if shared.
// No callback, rejection or error must ever permit execution.
type ApprovalFunc func(ctx context.Context, info schema.ToolInfo, call schema.ToolCall) (bool, error)
