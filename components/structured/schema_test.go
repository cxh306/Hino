package structured

import (
	"encoding/json"
	"testing"
)

type QueryPortInput struct {
	Port int `json:"port" jsonschema:"required,minimum=1,maximum=65535"`
}

func TestSchemaFor(t *testing.T) {
	raw, err := SchemaFor[QueryPortInput]()
	if err != nil {
		t.Fatal(err)
	}

	if !json.Valid(raw) {
		t.Fatal("invalid schema JSON")
	}

	var doc map[string]any

	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}

	if doc["type"] != "object" {
		t.Fatalf("unexpected schema type: %v", doc["type"])
	}

	if doc["additionalProperties"] != false {
		t.Fatal("additional properties should be disabled")
	}
}

func TestSchemaForNilType(t *testing.T) {
	_, err := schemaForType(nil)

	if err == nil {
		t.Fatal("expected error for nil type")
	}
}

func TestCompileInvalidSchema(t *testing.T) {
	tests := []struct {
		name string
		raw  json.RawMessage
	}{
		{"empty", nil},
		{"invalid_json", json.RawMessage(`{`)},
		{"invalid_type", json.RawMessage(`{"type":"unknown"}`)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := CompileSchema(tt.raw)

			if err == nil {
				t.Fatal("expected compile error")
			}
		})
	}
}

func TestSchemaValidation(t *testing.T) {
	raw, err := SchemaFor[QueryPortInput]()
	if err != nil {
		t.Fatal(err)
	}

	compiled, err := CompileSchema(raw)
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name  string
		input any
		valid bool
	}{
		{
			"valid",
			map[string]any{"port": 8090},
			true,
		},
		{
			"minimum",
			map[string]any{"port": 1},
			true,
		},
		{
			"maximum",
			map[string]any{"port": 65535},
			true,
		},
		{
			"below_minimum",
			map[string]any{"port": 0},
			false,
		},
		{
			"above_maximum",
			map[string]any{"port": 65536},
			false,
		},
		{
			"wrong_type",
			map[string]any{"port": "8090"},
			false,
		},
		{
			"missing_required",
			map[string]any{},
			false,
		},
		{
			"additional_property",
			map[string]any{
				"port": 8090,
				"host": "localhost",
			},
			false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := compiled.Validate(tt.input)

			if (err == nil) != tt.valid {
				t.Fatalf(
					"Validate(%v): err=%v, want valid=%v",
					tt.input, err, tt.valid,
				)
			}
		})
	}
}
