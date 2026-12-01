package runtime

import "errors"

var (
	ErrInvalidBudget = errors.New(
		"invalid run budget",
	)

	ErrBudgetExceeded = errors.New(
		"run budget exceeded",
	)

	ErrModelBudgetExceeded = errors.New(
		"model call budget exceeded",
	)

	ErrToolBudgetExceeded = errors.New(
		"tool call budget exceeded",
	)

	ErrInvalidConsumption = errors.New(
		"invalid budget consumption",
	)

	ErrInvalidTransition = errors.New(
		"invalid run status transition",
	)

	ErrInvalidRunID = errors.New(
		"invalid run id",
	)

	ErrInvalidRunResult = errors.New(
		"invalid run result",
	)
)
