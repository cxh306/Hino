package graph

import "context"

type Edge struct {
	From string
	To   string
}

type EdgeCondition func(
	ctx context.Context,
	output any,
) (bool, error)
