package compose

import (
	"context"
	"fmt"
	"reflect"
)

type GraphBranchCondition[T any] func(
	ctx context.Context,
	input T,
) (string, error)

type GraphBranch struct {
	invoke func(
		ctx context.Context,
		input any,
	) (string, error)

	inputType reflect.Type
	endNodes  map[string]bool
}

func NewGraphBranch[T any](
	condition GraphBranchCondition[T],
	endNodes map[string]bool,
) *GraphBranch {
	if condition == nil {
		panic("branch condition must not be nil")
	}

	targets := make(map[string]bool, len(endNodes))

	for key, enabled := range endNodes {
		if enabled {
			targets[key] = true
		}
	}

	inputType := reflect.TypeFor[T]()

	return &GraphBranch{
		inputType: inputType,
		endNodes:  targets,

		invoke: func(
			ctx context.Context,
			input any,
		) (string, error) {
			typed, ok := input.(T)

			if !ok {
				if input == nil &&
					isNilAssignableType(inputType) {
					var zero T
					typed = zero
				} else {
					return "", fmt.Errorf(
						"unexpected branch input type: "+
							"expected %v, got %T",
						inputType,
						input,
					)
				}
			}

			return condition(ctx, typed)
		},
	}
}

func (b *GraphBranch) resolve(
	ctx context.Context,
	input any,
) (string, error) {
	next, err := b.invoke(ctx, input)

	if err != nil {
		return "", err
	}

	if !b.endNodes[next] {
		return "", fmt.Errorf(
			"branch returned undeclared target %q",
			next,
		)
	}

	return next, nil
}
