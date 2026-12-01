package structured

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"

	reflector "github.com/invopop/jsonschema"
	validator "github.com/santhosh-tekuri/jsonschema/v6"
)

func SchemaFor[T any]() (json.RawMessage, error) {
	return schemaForType(reflect.TypeFor[T]())
}

func CompileSchema(
	raw json.RawMessage,
) (*validator.Schema, error) {
	const resource = "schema.json"
	doc, err := validator.UnmarshalJSON(bytes.NewReader(raw))

	if err != nil {
		return nil, fmt.Errorf("decode schema: %w", err)
	}
	compiler := validator.NewCompiler()

	if err := compiler.AddResource(resource, doc); err != nil {
		return nil, fmt.Errorf("add schema resource: %w", err)
	}

	compiled, err := compiler.Compile("schema.json")
	if err != nil {
		return nil, fmt.Errorf("compile schema: %w", err)
	}

	return compiled, nil
}

func schemaForType(
	t reflect.Type,
) (json.RawMessage, error) {
	if t == nil {
		return nil, fmt.Errorf("schema type cannot be nil")
	}

	r := reflector.Reflector{
		AllowAdditionalProperties: false,
		ExpandedStruct:            true,
	}

	raw, err := json.Marshal(r.ReflectFromType(t))
	if err != nil {
		return nil, fmt.Errorf(
			"marshal schema for %s: %w", t, err,
		)
	}

	return raw, nil
}
