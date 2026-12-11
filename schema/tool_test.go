package schema

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/eino-contrib/jsonschema"
)

func TestParamsNil(t *testing.T) {
	var params *ParamsOneOf

	sc, err := params.ToJSONSchema()

	if err != nil || sc != nil {
		t.Fatalf("got %v, %v", sc, err)
	}
}

func TestParamsEmpty(t *testing.T) {
	params := NewParamsOneOfByParams(
		map[string]*ParameterInfo{},
	)

	sc, err := params.ToJSONSchema()

	if err != nil {
		t.Fatal(err)
	}

	if sc.Type != "object" || sc.Properties == nil {
		t.Fatal("expected empty object schema")
	}

	if len(sc.Required) != 0 {
		t.Fatal("unexpected required fields")
	}
}

func TestParamsPrimitiveTypes(t *testing.T) {
	for _, typ := range []DataType{
		String, Integer, Number, Boolean, Null,
	} {
		t.Run(string(typ), func(t *testing.T) {
			sc := paramInfoToJSONSchema(
				&ParameterInfo{
					Type: typ,
					Desc: "description",
				},
			)

			if sc.Type != string(typ) ||
				sc.Description != "description" {
				t.Fatalf("unexpected schema: %+v", sc)
			}
		})
	}
}

func TestParamsNested(t *testing.T) {
	params := NewParamsOneOfByParams(
		map[string]*ParameterInfo{
			"filters": {
				Type:     Array,
				Required: true,
				ElemInfo: &ParameterInfo{
					Type: Object,
					SubParams: map[string]*ParameterInfo{
						"field": {
							Type:     String,
							Required: true,
						},
						"operator": {
							Type: String,
							Enum: []string{"eq", "gt"},
						},
					},
				},
			},
		},
	)

	sc, err := params.ToJSONSchema()

	if err != nil {
		t.Fatal(err)
	}

	filters, ok := sc.Properties.Get("filters")

	if !ok || filters.Type != "array" {
		t.Fatal("missing filters array")
	}

	if filters.Items == nil ||
		filters.Items.Type != "object" {
		t.Fatal("incorrect array item schema")
	}

	field, ok := filters.Items.Properties.Get("field")

	if !ok || field.Type != "string" {
		t.Fatal("incorrect nested property")
	}

	operator, ok := filters.Items.Properties.Get(
		"operator",
	)

	if !ok || !reflect.DeepEqual(
		operator.Enum, []any{"eq", "gt"},
	) {
		t.Fatal("incorrect enum")
	}

	if !reflect.DeepEqual(
		filters.Items.Required,
		[]string{"field"},
	) {
		t.Fatal("incorrect nested required")
	}

	if !reflect.DeepEqual(
		sc.Required,
		[]string{"filters"},
	) {
		t.Fatal("incorrect root required")
	}
}

func TestParamsRequiredOrder(t *testing.T) {
	params := NewParamsOneOfByParams(
		map[string]*ParameterInfo{
			"z": {
				Type:     String,
				Required: true,
			},
			"a": {
				Type:     Integer,
				Required: true,
			},
		},
	)

	sc, err := params.ToJSONSchema()

	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(
		sc.Required,
		[]string{"a", "z"},
	) {
		t.Fatalf("required = %v", sc.Required)
	}
}

func TestParamsJSONSchemaPassthrough(t *testing.T) {
	original := &jsonschema.Schema{
		Type: "object",
	}

	params := NewParamsOneOfByJSONSchema(original)
	sc, err := params.ToJSONSchema()

	if err != nil || sc != original {
		t.Fatal("expected original schema pointer")
	}
}

func TestToolInfoJSONRoundTrip(t *testing.T) {
	cases := []struct {
		name   string
		params *ParamsOneOf
	}{
		{"nil", nil},
		{
			"empty",
			NewParamsOneOfByParams(
				map[string]*ParameterInfo{},
			),
		},
		{
			"params",
			NewParamsOneOfByParams(
				map[string]*ParameterInfo{
					"query": {
						Type:     String,
						Required: true,
					},
				},
			),
		},
		{
			"schema",
			NewParamsOneOfByJSONSchema(
				&jsonschema.Schema{Type: "object"},
			),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			original := ToolInfo{
				Name:        "search",
				Desc:        "search documents",
				Description: "legacy description",
				Parameters: json.RawMessage(
					`{"type":"object"}`,
				),
				ParamsOneOf: tc.params,
			}

			data, err := json.Marshal(original)

			if err != nil {
				t.Fatal(err)
			}

			var decoded ToolInfo

			if err := json.Unmarshal(
				data, &decoded,
			); err != nil {
				t.Fatal(err)
			}

			if decoded.Name != original.Name ||
				decoded.Desc != original.Desc ||
				decoded.Description != original.Description ||
				string(decoded.Parameters) !=
					string(original.Parameters) {
				t.Fatal("tool metadata lost")
			}

			if (original.ParamsOneOf == nil) !=
				(decoded.ParamsOneOf == nil) {
				t.Fatal("parameter presence lost")
			}

			before, err := original.ToJSONSchema()
			if err != nil {
				t.Fatal(err)
			}

			after, err := decoded.ToJSONSchema()
			if err != nil {
				t.Fatal(err)
			}

			a, err := json.Marshal(before)
			if err != nil {
				t.Fatal(err)
			}

			b, err := json.Marshal(after)
			if err != nil {
				t.Fatal(err)
			}

			if string(a) != string(b) {
				t.Fatalf("%s != %s", a, b)
			}
		})
	}
}

func TestToolInfoJSONReset(t *testing.T) {
	info := ToolInfo{
		ParamsOneOf: NewParamsOneOfByParams(
			map[string]*ParameterInfo{
				"query": {Type: String},
			},
		),
	}

	if err := json.Unmarshal(
		[]byte(`{"name":"new"}`), &info,
	); err != nil {
		t.Fatal(err)
	}

	if info.ParamsOneOf != nil {
		t.Fatal("stale params retained")
	}
}

func TestToolInfoClone(t *testing.T) {
	original := ToolInfo{
		Parameters: json.RawMessage(
			`{"type":"object"}`,
		),
		ParamsOneOf: NewParamsOneOfByParams(
			map[string]*ParameterInfo{
				"query": {
					Type: String,
					Enum: []string{"a", "b"},
				},
			},
		),
	}

	cloned := original.Clone()

	cloned.params["query"].Type = Integer
	cloned.params["query"].Enum[0] = "changed"
	cloned.Parameters[0] = 'x'

	if original.params["query"].Type != String {
		t.Fatal("shared parameter node")
	}

	if original.params["query"].Enum[0] != "a" {
		t.Fatal("shared enum")
	}

	if !json.Valid(original.Parameters) {
		t.Fatal("shared legacy parameters")
	}
}

func TestToolInfoCloneImmutableSchema(t *testing.T) {
	sc := &jsonschema.Schema{Type: "object"}

	original := ToolInfo{
		ParamsOneOf: NewParamsOneOfByJSONSchema(sc),
	}

	cloned := original.Clone()

	if cloned.ParamsOneOf == original.ParamsOneOf {
		t.Fatal("shared parameter container")
	}

	if cloned.jsonschema != sc {
		t.Fatal("expected shared immutable schema")
	}
}
