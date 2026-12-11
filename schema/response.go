package schema

import "encoding/json"

type FinishReason string

const (
	FinishStop      = "stop"
	FinishToolCalls = "tool_calls"
	FinishLength    = "length"
	FinishRefusal   = "refusal"
	FinishUnknown   = "unknown"
)

type ResponseFormat struct {
	Name   string
	Schema json.RawMessage
	Strict bool
}
