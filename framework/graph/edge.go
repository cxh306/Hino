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

type DependencyType uint8

const (
	DependencyStrong DependencyType = iota
	DependencyWeak
)
