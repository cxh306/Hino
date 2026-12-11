package schema

import (
	"encoding/json"
	"sort"

	"github.com/eino-contrib/jsonschema"
	orderedmap "github.com/wk8/go-ordered-map/v2"
)

type DataType string

const (
	Object  DataType = "object"
	Number  DataType = "number"
	Integer DataType = "integer"
	String  DataType = "string"
	Array   DataType = "array"
	Null    DataType = "null"
	Boolean DataType = "boolean"
)

type ToolChoice string

const (
	ToolChoiceForbidden ToolChoice = "forbidden"
	ToolChoiceAllowed   ToolChoice = "allowed"
	ToolChoiceForced    ToolChoice = "forced"
)

type ToolInfo struct {
	Name  string
	Desc  string
	Extra map[string]any

	*ParamsOneOf

	// Hino legacy fields.
	Description  string
	Parameters   json.RawMessage
	ParallelSafe bool `json:"-"`
}

type ParameterInfo struct {
	Type      DataType
	ElemInfo  *ParameterInfo
	SubParams map[string]*ParameterInfo
	Desc      string
	Enum      []string
	Required  bool
}

type ParamsOneOf struct {
	params     map[string]*ParameterInfo
	jsonschema *jsonschema.Schema
}

func NewParamsOneOfByParams(
	params map[string]*ParameterInfo,
) *ParamsOneOf {
	return &ParamsOneOf{
		params: params,
	}
}

func NewParamsOneOfByJSONSchema(
	sc *jsonschema.Schema,
) *ParamsOneOf {
	return &ParamsOneOf{
		jsonschema: sc,
	}
}

func (p *ParamsOneOf) ToJSONSchema() (
	*jsonschema.Schema,
	error,
) {
	if p == nil {
		return nil, nil
	}

	if p.params != nil {
		properties, required :=
			convertProperties(p.params)

		return &jsonschema.Schema{
			Type:       string(Object),
			Properties: properties,
			Required:   required,
		}, nil
	}

	return p.jsonschema, nil
}

func paramInfoToJSONSchema(
	param *ParameterInfo,
) *jsonschema.Schema {
	sc := &jsonschema.Schema{
		Type:        string(param.Type),
		Description: param.Desc,
	}
	if len(param.Enum) > 0 {
		sc.Enum = make([]any, len(param.Enum))

		for i, value := range param.Enum {
			sc.Enum[i] = value
		}
	}

	if param.ElemInfo != nil {
		sc.Items = paramInfoToJSONSchema(param.ElemInfo)
	}

	if len(param.SubParams) > 0 {
		sc.Properties, sc.Required = convertProperties(param.SubParams)
	}

	return sc
}

func convertProperties(
	params map[string]*ParameterInfo,
) (
	*orderedmap.OrderedMap[string, *jsonschema.Schema],
	[]string,
) {
	properties := orderedmap.New[
		string, *jsonschema.Schema,
	]()

	keys := make([]string, 0, len(params))
	required := make([]string, 0, len(params))

	for name := range params {
		keys = append(keys, name)
	}

	sort.Strings(keys)

	for _, name := range keys {
		param := params[name]

		properties.Set(
			name,
			paramInfoToJSONSchema(param),
		)

		if param.Required {
			required = append(required, name)
		}
	}

	return properties, required
}

// Hino legacy result.
type ToolResult struct {
	CallID  string
	Name    string
	Content string
	IsError bool
}
