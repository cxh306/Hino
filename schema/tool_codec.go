package schema

import (
	"bytes"
	"encoding/gob"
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
}

func (t ToolInfo) MarshalJSON() ([]byte, error) {
	wire := toolInfoWire{
		Name:  t.Name,
		Desc:  t.Desc,
		Extra: t.Extra,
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

// Gob serialization preserves the private parameter representation.
type toolInfoForGob struct {
	Name, Desc     string
	Extra          map[string]any
	HasParamsOneOf bool
	Params         map[string]*ParameterInfo
	JSONSchema     *string
}

func (t ToolInfo) GobEncode() ([]byte, error) {
	w := toolInfoForGob{Name: t.Name, Desc: t.Desc, Extra: t.Extra, HasParamsOneOf: t.ParamsOneOf != nil}
	if t.ParamsOneOf != nil {
		w.Params = t.params
		if t.jsonschema != nil {
			raw, err := json.Marshal(t.jsonschema)
			if err != nil {
				return nil, err
			}
			s := string(raw)
			w.JSONSchema = &s
		}
	}
	var b bytes.Buffer
	err := gob.NewEncoder(&b).Encode(w)
	return b.Bytes(), err
}
func (t *ToolInfo) GobDecode(data []byte) error {
	var w toolInfoForGob
	if err := gob.NewDecoder(bytes.NewReader(data)).Decode(&w); err != nil {
		return err
	}
	result := ToolInfo{Name: w.Name, Desc: w.Desc, Extra: w.Extra}
	if w.HasParamsOneOf {
		p := &ParamsOneOf{params: w.Params}
		if w.JSONSchema != nil {
			p.jsonschema = new(jsonschema.Schema)
			if err := json.Unmarshal([]byte(*w.JSONSchema), p.jsonschema); err != nil {
				return err
			}
		}
		if p.params == nil && p.jsonschema == nil {
			p.params = map[string]*ParameterInfo{}
		}
		result.ParamsOneOf = p
	}
	*t = result
	return nil
}
