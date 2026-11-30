package schema

import (
	"bytes"
	"slices"
)

func (m Message) Clone() Message {
	m.ToolCalls = slices.Clone(m.ToolCalls)
	return m
}

func (t ToolInfo) Clone() ToolInfo {
	t.Parameters = bytes.Clone(t.Parameters)
	return t
}

func (r GenerateRequest) Clone() GenerateRequest {
	r.History = slices.Clone(r.History)

	for i := range r.History {
		r.History[i] = r.History[i].Clone()
	}

	r.ToolInfo = slices.Clone(r.ToolInfo)

	for i := range r.ToolInfo {
		r.ToolInfo[i] = r.ToolInfo[i].Clone()
	}

	return r
}

func (r GenerateResponse) Clone() GenerateResponse {
	r.Message = r.Message.Clone()
	return r
}
