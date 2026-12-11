package token

import (
	"bytes"
	"hino/schema"
	"slices"
)

// BudgetInput contains only data relevant to context budgeting, not the model API.
type BudgetInput struct {
	History         []*schema.Message
	ToolInfo        []schema.ToolInfo
	MaxOutputTokens int
	ResponseFormat  *schema.ResponseFormat
}

func (r BudgetInput) Clone() BudgetInput {
	r.History = slices.Clone(r.History)
	for i := range r.History {
		r.History[i] = r.History[i].Clone()
	}
	r.ToolInfo = slices.Clone(r.ToolInfo)
	for i := range r.ToolInfo {
		r.ToolInfo[i] = r.ToolInfo[i].Clone()
	}
	if r.ResponseFormat != nil {
		f := *r.ResponseFormat
		f.Schema = bytes.Clone(f.Schema)
		r.ResponseFormat = &f
	}
	return r
}
