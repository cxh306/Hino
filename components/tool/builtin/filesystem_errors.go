package builtin

// builtinError 只包含可以安全反馈给模型的固定错误信息。
type builtinError string

func (e builtinError) Error() string {
	return string(e)
}

func (e builtinError) ToolFeedback() string {
	return string(e)
}

const (
	ErrInvalidPath builtinError = "invalid relative file path"

	ErrFileTooLarge builtinError = "file exceeds the allowed size"

	ErrNotRegularFile builtinError = "not a regular file"

	ErrInvalidText builtinError = "file is not valid UTF-8 text"

	ErrLogOutputTooLarge builtinError = "log output too large; request fewer lines"
)
