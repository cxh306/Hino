package schema

import (
	"encoding/json"

	"github.com/eino-contrib/jsonschema"
)

type toolInfoWire struct {
	Name           string                    `json:"name,omitempty"`
	Desc           string                    `json:"desc,omitempty"`
	Extra          map[string]any            `json:"extra,omitempty"`
	HasParamsOneOf bool                      `json:"has_params_one_of,omitempty"`
	Params         map[string]*ParameterInfo `json:"params,omitempty"`
	JSONSchema     *jsonschema.Schema        `json:"json_schema,omitempty"`

	// Hino legacy fields.
	Description string          `json:"Description,omitempty"`
	Parameters  json.RawMessage `json:"Parameters,omitempty"`
}

func (t ToolInfo) MarshalJSON() ([]byte, error) {
	wire := toolInfoWire{
		Name:        t.Name,
		Desc:        t.Desc,
		Extra:       t.Extra,
		Description: t.Description,
		Parameters:  t.Parameters,
	}

	if t.ParamsOneOf != nil {
		wire.HasParamsOneOf = true
		wire.Params = t.params
		wire.JSONSchema = t.jsonschema
	}

	return json.Marshal(wire)
}

func (t *ToolInfo) UnmarshalJSON(data []byte) error {
	var wire toolInfoWire

	if err := json.Unmarshal(data, &wire); err != nil {
		return err
	}

	t.Name = wire.Name
	t.Desc = wire.Desc
	t.Extra = wire.Extra
	t.Description = wire.Description
	t.Parameters = wire.Parameters
	t.ParallelSafe = false
	t.ParamsOneOf = nil

	if wire.HasParamsOneOf {
		t.ParamsOneOf = &ParamsOneOf{
			params:     wire.Params,
			jsonschema: wire.JSONSchema,
		}

		if t.params == nil && t.jsonschema == nil {
			t.params = map[string]*ParameterInfo{}
		}
	}

	return nil
}
