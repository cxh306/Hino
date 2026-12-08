package tool

import "errors"

var (
	ErrInvalidArguments = errors.New("invalid tool arguments")
	ErrToolExecution    = errors.New("tool execution failed")
	ErrOutputEncode     = errors.New("tool output encode failed")
	ErrInvalidConfig    = errors.New("invalid tool config")

	ErrNilTool       = errors.New("tool cannot be nil")
	ErrDuplicateTool = errors.New("duplicate tool name")

	ErrInvalidToolCall  = errors.New("invalid tool call")
	ErrDuplicateCallID  = errors.New("duplicate tool call id")
	ErrBatchTooLarge    = errors.New("tool batch too large")
	ErrToolNotFound     = errors.New("tool not found")
	ErrToolPanic        = errors.New("tool execution panic")
	ErrPermissionDenied = errors.New("tool permission denied; do not retry without authorization")
)
