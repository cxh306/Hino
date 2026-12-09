package schema

import (
	"encoding/json"
)

// ToolCapability is declared by trusted tool authors, never inferred from model input.
type ToolCapability string

const (
	CapabilityRead    ToolCapability = "read"
	CapabilityWrite   ToolCapability = "write"
	CapabilityExecute ToolCapability = "execute"
)

type ToolInfo struct {
	Name         string
	Description  string
	Parameters   json.RawMessage
	ParallelSafe bool           `json:"-"`
	Capability   ToolCapability `json:"-"`

	// RetainResult keeps bounded tool output in the run's step records when offloaded.
	RetainResult bool `json:"-"`
}

type ToolCall struct {
	ID        string
	Name      string
	Arguments string
}

type ToolResult struct {
	CallID  string
	Name    string
	Content string
	IsError bool

	// OutcomeUnknown means a potentially mutating tool was invoked but its effect is unconfirmed.
	OutcomeUnknown bool `json:",omitempty"`

	ArtifactID    string `json:",omitempty"`
	OriginalRunes int    `json:",omitempty"`
}
