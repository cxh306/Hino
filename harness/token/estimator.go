package token

import "hino/schema"

const (
	asciiCharsPerToken = 4
	messageOverhead    = 4
	toolCallOverhead   = 4
	toolInfoOverhead   = 4
	requestOverhead    = 3
)

type Estimator struct{}

func NewEstimator() *Estimator {
	return &Estimator{}
}

func (e *Estimator) CountInput(
	request schema.GenerateRequest,
) int {
	total := requestOverhead

	for _, message := range request.History {
		total += estimateMessage(message)
	}

	for _, tool := range request.ToolInfo {
		total += estimateTool(tool)
	}

	if format := request.ResponseFormat; format != nil {
		total += estimateText(format.Name)
		total += estimateText(string(format.Schema))
		total += 8
	}

	return total
}

func estimateText(text string) int {
	var asciiCount, unicodeCount int

	for _, r := range text {
		if r <= 127 {
			asciiCount++
		} else {
			unicodeCount++
		}
	}

	return (asciiCount+asciiCharsPerToken-1)/
		asciiCharsPerToken + unicodeCount
}

func estimateMessage(message schema.Message) int {
	total := messageOverhead

	total += estimateText(string(message.Role))
	total += estimateText(message.Content)
	total += estimateText(message.ToolCallID)

	for _, call := range message.ToolCalls {
		total += estimateToolCall(call)
	}

	return total
}
func estimateToolCall(call schema.ToolCall) int {
	total := toolCallOverhead

	total += estimateText(call.ID)
	total += estimateText(call.Name)
	total += estimateText(call.Arguments)

	return total
}

func estimateTool(tool schema.ToolInfo) int {
	total := toolInfoOverhead

	total += estimateText(tool.Name)
	total += estimateText(tool.Description)
	total += estimateText(string(tool.Parameters))

	return total
}
