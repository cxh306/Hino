package utils

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	modelSchema "github.com/eino-contrib/jsonschema"
	validator "github.com/santhosh-tekuri/jsonschema/v6"

	"hino/components/structured"
	"hino/components/tool"
	"hino/schema"
)

// Construction-time options.
// Distinct from invocation-time tool.Option.
type Option struct {
	apply func(*buildOptions)
}

type buildOptions struct {
	parallelSafe bool
}

func WithParallelSafe(enabled bool) Option {
	return Option{
		apply: func(o *buildOptions) {
			o.parallelSafe = enabled
		},
	}
}

func getBuildOptions(opts ...Option) buildOptions {
	var result buildOptions

	for _, opt := range opts {
		if opt.apply != nil {
			opt.apply(&result)
		}
	}

	return result
}

// Shared metadata and argument validation.
type toolCore[T any] struct {
	info     *schema.ToolInfo
	compiled *validator.Schema
}

func validateInfo(info *schema.ToolInfo) error {
	if info == nil {
		return fmt.Errorf(
			"%w: tool info is required",
			tool.ErrInvalidConfig,
		)
	}

	if !tool.ValidToolName(info.Name) {
		return fmt.Errorf(
			"%w: invalid tool name %q",
			tool.ErrInvalidConfig,
			info.Name,
		)
	}

	if strings.TrimSpace(info.Desc) == "" {
		return fmt.Errorf(
			"%w: description is required",
			tool.ErrInvalidConfig,
		)
	}

	return nil
}

func inferCore[T any](
	registry *structured.SchemaRegistry,
	name, desc string,
	opts ...Option,
) (*toolCore[T], error) {
	if registry == nil {
		return nil, fmt.Errorf(
			"%w: schema registry is required",
			tool.ErrInvalidConfig,
		)
	}

	options := getBuildOptions(opts...)

	info := &schema.ToolInfo{
		Name:         name,
		Desc:         desc,
		ParallelSafe: options.parallelSafe,
	}

	if err := validateInfo(info); err != nil {
		return nil, err
	}

	raw, compiled, err :=
		structured.GetSchema[T](registry)

	if err != nil {
		return nil, fmt.Errorf(
			"get input schema: %w", err,
		)
	}

	var definition modelSchema.Schema

	if err := json.Unmarshal(
		raw, &definition,
	); err != nil {
		return nil, fmt.Errorf(
			"%w: decode schema: %w",
			tool.ErrInvalidConfig, err,
		)
	}

	if definition.Type != "object" {
		return nil, fmt.Errorf(
			"%w: input schema must be an object",
			tool.ErrInvalidConfig,
		)
	}

	info.ParamsOneOf =
		schema.NewParamsOneOfByJSONSchema(
			&definition,
		)

	return &toolCore[T]{
		info:     info,
		compiled: compiled,
	}, nil
}

func newCore[T any](
	info *schema.ToolInfo,
) (*toolCore[T], error) {
	if err := validateInfo(info); err != nil {
		return nil, err
	}

	sc, err := info.ToJSONSchema()

	if err != nil {
		return nil, fmt.Errorf(
			"%w: convert schema: %w",
			tool.ErrInvalidConfig, err,
		)
	}

	if sc == nil || sc.Type != "object" {
		return nil, fmt.Errorf(
			"%w: input schema must be an object",
			tool.ErrInvalidConfig,
		)
	}

	raw, err := json.Marshal(sc)

	if err != nil {
		return nil, fmt.Errorf(
			"%w: encode schema: %w",
			tool.ErrInvalidConfig, err,
		)
	}

	compiled, err := structured.CompileSchema(raw)

	if err != nil {
		return nil, fmt.Errorf(
			"%w: compile schema: %w",
			tool.ErrInvalidConfig, err,
		)
	}

	var definition modelSchema.Schema

	if err := json.Unmarshal(
		raw, &definition,
	); err != nil {
		return nil, fmt.Errorf(
			"%w: decode schema: %w",
			tool.ErrInvalidConfig, err,
		)
	}

	copied := info.Clone()

	copied.ParamsOneOf =
		schema.NewParamsOneOfByJSONSchema(
			&definition,
		)

	return &toolCore[T]{
		info:     &copied,
		compiled: compiled,
	}, nil
}

func (c *toolCore[T]) Info(
	ctx context.Context,
) (*schema.ToolInfo, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	copied := c.info.Clone()

	return &copied, nil
}

func (c *toolCore[T]) parseArguments(
	ctx context.Context,
	arguments string,
) (T, error) {
	var zero T

	if err := ctx.Err(); err != nil {
		return zero, err
	}

	input, err := structured.ParseOutput[T](
		arguments,
		c.compiled,
	)

	if err != nil {
		return zero, fmt.Errorf(
			"%w: tool %q: %w",
			tool.ErrInvalidArguments,
			c.info.Name,
			err,
		)
	}

	if err := ctx.Err(); err != nil {
		return zero, err
	}

	return input, nil
}

func marshalString(output any) (string, error) {
	if text, ok := output.(string); ok {
		return text, nil
	}

	raw, err := json.Marshal(output)

	if err != nil {
		return "", fmt.Errorf(
			"%w: %w",
			tool.ErrOutputEncode,
			err,
		)
	}

	return string(raw), nil
}
