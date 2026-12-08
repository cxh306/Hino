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

	ErrInvalidAgentConfig = errors.New(
		"invalid agent config",
	)

	ErrInvalidPrompt = errors.New(
		"invalid user prompt",
	)

	ErrInvalidModelResponse = errors.New(
		"invalid model response",
	)

	ErrModelOutputTruncated = errors.New(
		"model output truncated",
	)

	ErrModelRefused = errors.New(
		"model refused the request",
	)

	ErrToolOutcomeUnknown = errors.New("tool outcome unknown; inspect external state before retrying")

	ErrInvalidToolResults = errors.New(
		"invalid tool results",
	)

	ErrInvalidPlan = errors.New("invalid task plan")

	ErrUnexpectedToolCalls = errors.New(
		"unexpected tool calls in text-only model request",
	)

	ErrInvalidVerification = errors.New("invalid verification")
	ErrVerificationFailed  = errors.New("task verification failed")
)
