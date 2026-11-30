package schema

type GenerateRequest struct {
	// 自行设计
	History         []Message
	ToolInfo        []ToolInfo
	MaxOutputTokens int
	Temperature     float64
}

type GenerateResponse struct {
	// 自行设计
	Message Message

	FinishReason FinishReason

	Usage TokenUsage
}

type FinishReason string

const (
	FinishStop      FinishReason = "stop"
	FinishToolCalls FinishReason = "tool_calls"
	FinishLength    FinishReason = "length"
	FinishRefusal   FinishReason = "refusal"
	FinishUnknown   FinishReason = "unknown"
)
