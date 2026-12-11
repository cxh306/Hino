package schema

import (
	"encoding/json"
	"github.com/eino-contrib/jsonschema"
	"maps"
	"slices"
)

func (src *Message) Clone() *Message {
	if src == nil {
		return nil
	}
	m := *src
	m.ToolCalls = slices.Clone(m.ToolCalls)

	for i := range m.ToolCalls {
		m.ToolCalls[i] = m.ToolCalls[i].Clone()
	}

	m.ResponseMeta = m.ResponseMeta.Clone()
	m.Extra = maps.Clone(m.Extra)

	return &m
}

func (t ToolInfo) Clone() ToolInfo {
	t.ParamsOneOf = t.ParamsOneOf.Clone()
	t.Extra = maps.Clone(t.Extra)

	return t
}

func (t ToolCall) Clone() ToolCall {
	if t.Index != nil {
		index := *t.Index
		t.Index = &index
	}

	t.Extra = maps.Clone(t.Extra)
	return t
}

func (m *ResponseMeta) Clone() *ResponseMeta {
	if m == nil {
		return nil
	}

	result := *m

	if m.Usage != nil {
		usage := *m.Usage
		result.Usage = &usage
	}

	if m.LogProbs != nil {
		probs := *m.LogProbs
		probs.Content = slices.Clone(probs.Content)

		for i := range probs.Content {
			p := &probs.Content[i]
			p.Bytes = slices.Clone(p.Bytes)
			p.TopLogProbs = slices.Clone(p.TopLogProbs)

			for j := range p.TopLogProbs {
				top := &p.TopLogProbs[j]
				top.Bytes = slices.Clone(top.Bytes)
			}
		}

		result.LogProbs = &probs
	}

	return &result
}

func (p *ParameterInfo) Clone() *ParameterInfo {
	if p == nil {
		return nil
	}

	result := *p
	result.Enum = slices.Clone(p.Enum)
	result.ElemInfo = p.ElemInfo.Clone()
	result.SubParams = maps.Clone(p.SubParams)

	for name, param := range result.SubParams {
		result.SubParams[name] = param.Clone()
	}

	return &result
}

func (p *ParamsOneOf) Clone() *ParamsOneOf {
	if p == nil {
		return nil
	}

	result := &ParamsOneOf{
		params:     maps.Clone(p.params),
		jsonschema: p.jsonschema,
	}

	// Valid JSON Schema definitions are copied across binding boundaries.
	if p.jsonschema != nil {
		if raw, err := json.Marshal(p.jsonschema); err == nil {
			var copied jsonschema.Schema
			if json.Unmarshal(raw, &copied) == nil {
				result.jsonschema = &copied
			}
		}
	}
	for name, param := range result.params {
		result.params[name] = param.Clone()
	}

	return result
}
