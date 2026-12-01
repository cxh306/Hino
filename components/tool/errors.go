package tool

import "errors"

var (
	ErrInvalidArguments = errors.New("invalid tool arguments")

	ErrToolExecution = errors.New("tool execution failed")

	ErrOutputEncode = errors.New("tool output encode failed")

	ErrInvalidConfig = errors.New("invalid tool config")

	ErrNilTool = errors.New("tool cannot be nil")

	ErrDuplicateTool = errors.New("duplicate tool name")
)
