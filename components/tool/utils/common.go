package utils

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"

	modelSchema "github.com/eino-contrib/jsonschema"
	validator "github.com/santhosh-tekuri/jsonschema/v6"
	"hino/components/structured"
	"hino/components/tool"
	"hino/schema"
)

// Construction-time options are independent from tool.Option.
type UnmarshalArguments func(context.Context, string) (any, error)
type MarshalOutput func(context.Context, any) (string, error)
type SchemaModifierFn func(string, reflect.Type, reflect.StructTag, *modelSchema.Schema)
type Option func(*toolOptions)
type toolOptions struct {
	um           UnmarshalArguments
	m            MarshalOutput
	scModifier   SchemaModifierFn
	parallelSafe bool
	validate     bool
}

func WithUnmarshalArguments(fn UnmarshalArguments) Option { return func(o *toolOptions) { o.um = fn } }
func WithMarshalOutput(fn MarshalOutput) Option           { return func(o *toolOptions) { o.m = fn } }
func WithSchemaModifier(fn SchemaModifierFn) Option {
	return func(o *toolOptions) { o.scModifier = fn }
}

// WithParallelSafe preserves Hino's executor scheduling policy.
func WithParallelSafe(enabled bool) Option { return func(o *toolOptions) { o.parallelSafe = enabled } }

// WithSchemaValidation opts into Hino's stricter JSON Schema validation.
// Like Eino, the default wrapper only decodes JSON into the Go input type.
func WithSchemaValidation() Option { return func(o *toolOptions) { o.validate = true } }
func getToolOptions(opts ...Option) toolOptions {
	var out toolOptions
	for _, opt := range opts {
		if opt != nil {
			opt(&out)
		}
	}
	return out
}
func GoStruct2ParamsOneOf[T any](opts ...Option) (*schema.ParamsOneOf, error) {
	o := getToolOptions(opts...)
	t := reflect.TypeFor[T]()
	r := &modelSchema.Reflector{Anonymous: true, DoNotReference: true, SchemaModifier: modelSchema.SchemaModifierFn(o.scModifier)}
	// Supply a non-nil value even for pointer input types.
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	sc := r.Reflect(reflect.New(t).Interface())
	if sc == nil {
		return nil, fmt.Errorf("%w: unable to infer schema", tool.ErrInvalidConfig)
	}
	sc.Version = ""
	return schema.NewParamsOneOfByJSONSchema(sc), nil
}
func GoStruct2ToolInfo[T any](name, desc string, opts ...Option) (*schema.ToolInfo, error) {
	params, err := GoStruct2ParamsOneOf[T](opts...)
	if err != nil {
		return nil, err
	}
	return &schema.ToolInfo{Name: name, Desc: desc, ParamsOneOf: params, ParallelSafe: getToolOptions(opts...).parallelSafe}, nil
}

type toolCore[T any] struct {
	info     *schema.ToolInfo
	compiled *validator.Schema
	options  toolOptions
	initErr  error
}

func inferCore[T any](name, desc string, opts ...Option) (*toolCore[T], error) {
	info, err := GoStruct2ToolInfo[T](name, desc, opts...)
	if err != nil {
		return nil, err
	}
	core := newCore[T](info, opts...)
	if core.initErr != nil {
		return nil, core.initErr
	}
	return core, nil
}
func newCore[T any](info *schema.ToolInfo, opts ...Option) *toolCore[T] {
	o := getToolOptions(opts...)
	c := &toolCore[T]{info: info, options: o}
	if info != nil {
		copied := info.Clone()
		if o.parallelSafe {
			copied.ParallelSafe = true
		}
		c.info = &copied
	}
	// Construction never returns an error. Optional validation errors are
	// reported by Info or Run, not hidden behind a panic.
	if o.validate {
		if info == nil {
			c.initErr = fmt.Errorf("%w: missing tool info", tool.ErrInvalidConfig)
			return c
		}
		sc, err := c.info.ToJSONSchema()
		if err != nil {
			c.initErr = fmt.Errorf("%w: %w", tool.ErrInvalidConfig, err)
			return c
		}
		if sc == nil {
			c.initErr = fmt.Errorf("%w: missing argument schema", tool.ErrInvalidConfig)
			return c
		}
		raw, err := json.Marshal(sc)
		if err == nil {
			c.compiled, err = structured.CompileSchema(raw)
		}
		if err != nil {
			c.initErr = fmt.Errorf("%w: %w", tool.ErrInvalidConfig, err)
		}
	}
	return c
}
func (c *toolCore[T]) Info(ctx context.Context) (*schema.ToolInfo, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if c.initErr != nil {
		return nil, c.initErr
	}
	if c.info == nil {
		return nil, nil
	}
	copied := c.info.Clone()
	return &copied, nil
}
func (c *toolCore[T]) name() string {
	if c.info == nil {
		return ""
	}
	return c.info.Name
}
func (c *toolCore[T]) GetType() string {
	parts := strings.Split(c.name(), "_")
	for i, s := range parts {
		if len(s) > 0 {
			parts[i] = strings.ToUpper(s[:1]) + strings.ToLower(s[1:])
		}
	}
	return strings.Join(parts, "")
}
func (c *toolCore[T]) parseArguments(ctx context.Context, args string) (T, error) {
	var zero T
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	if c.initErr != nil {
		return zero, c.initErr
	}
	var result T
	var err error
	if c.options.um != nil {
		var raw any
		raw, err = c.options.um(ctx, args)
		if err == nil {
			var ok bool
			result, ok = raw.(T)
			if !ok {
				err = fmt.Errorf("expected %T, got %T", zero, raw)
			}
		}
	} else if c.compiled != nil {
		result, err = structured.ParseOutput[T](args, c.compiled)
	} else {
		err = json.Unmarshal([]byte(args), &result)
	}
	if err != nil {
		return zero, fmt.Errorf("%w: tool %q: %w", tool.ErrInvalidArguments, c.name(), err)
	}
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	return result, nil
}
func (c *toolCore[T]) encode(ctx context.Context, output any) (string, error) {
	if c.options.m != nil {
		out, err := c.options.m(ctx, output)
		if err != nil {
			return "", fmt.Errorf("%w: %w", tool.ErrOutputEncode, err)
		}
		return out, nil
	}
	return marshalString(output)
}
func marshalString(output any) (string, error) {
	if text, ok := output.(string); ok {
		return text, nil
	}
	raw, err := json.Marshal(output)
	if err != nil {
		return "", fmt.Errorf("%w: %w", tool.ErrOutputEncode, err)
	}
	return string(raw), nil
}
