package tool

// ExecutionResult is Hino executor bookkeeping, not the model output protocol.
type ExecutionResult struct {
	CallID  string
	Name    string
	Content string
	IsError bool
}
