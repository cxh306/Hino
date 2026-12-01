package structured

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sync"

	validator "github.com/santhosh-tekuri/jsonschema/v6"
)

type SchemaRegistry struct {
	entries sync.Map
}

type schemaEntry struct {
	once     sync.Once
	raw      json.RawMessage
	compiled *validator.Schema
	err      error
}

func NewSchemaRegistry() *SchemaRegistry {
	return &SchemaRegistry{
		entries: sync.Map{},
	}
}

func (r *SchemaRegistry) Get(
	t reflect.Type,
) (json.RawMessage, *validator.Schema, error) {
	if t == nil {
		return nil, nil, fmt.Errorf("schema type cannot be nil")
	}

	value, _ := r.entries.LoadOrStore(t, &schemaEntry{})
	entry := value.(*schemaEntry)
	entry.once.Do(func() {
		schema, err := schemaForType(t)

		if err != nil {
			entry.err = fmt.Errorf(
				"generate schema for %s: %w", t, err,
			)
			return
		}

		compiled, err := CompileSchema(schema)
		if err != nil {
			entry.err = fmt.Errorf(
				"compile schema for %s: %w", t, err,
			)
			return
		}
		entry.raw, entry.compiled = schema, compiled
	})

	if entry.err != nil {
		return nil, nil, entry.err
	}

	return bytes.Clone(entry.raw), entry.compiled, nil
}

func GetSchema[T any](
	registry *SchemaRegistry,
) (json.RawMessage, *validator.Schema, error) {
	if registry == nil {
		return nil, nil, errors.New("schema registry cannot be nil")
	}
	return registry.Get(reflect.TypeFor[T]())
}
