package graph

import "context"

type nodeContextKey struct{}

func withNodeContext(
	ctx context.Context,
	nodeID string,
) (context.Context, context.CancelFunc) {
	ctx = context.WithValue(
		ctx,
		nodeContextKey{},
		nodeID,
	)

	return context.WithCancel(ctx)
}

// NodeIDFromContext 获取当前执行节点的 ID。
func NodeIDFromContext(
	ctx context.Context,
) (string, bool) {
	id, ok := ctx.Value(
		nodeContextKey{},
	).(string)

	return id, ok
}
