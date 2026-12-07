package schema

import (
	"encoding/json"
)

type ToolInfo struct {
	Name         string
	Description  string
	Parameters   json.RawMessage
	ParallelSafe bool `json:"-"`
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
