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

	ArtifactID    string `json:",omitempty"`
	OriginalRunes int    `json:",omitempty"`
}
