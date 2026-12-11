package utils

import (
	"context"
	"fmt"

	"hino/components/structured"
	"hino/components/tool"
	"hino/schema"
)

type StreamFunc[T, D any] func(
	ctx context.Context,
	input T,
) (*schema.StreamReader[D], error)

type OptionableStreamFunc[T, D any] func(
	ctx context.Context,
	input T,
	opts ...tool.Option,
) (*schema.StreamReader[D], error)

type streamableTool[T, D any] struct {
	*toolCore[T]

	fn OptionableStreamFunc[T, D]
}

var _ tool.StreamableTool = (*streamableTool[struct{}, struct{}])(nil)

func InferStreamTool[T, D any](
	registry *structured.SchemaRegistry,
	name, desc string,
	fn StreamFunc[T, D],
	opts ...Option,
) (tool.StreamableTool, error) {
	if fn == nil {
		return nil, fmt.Errorf(
			"%w: nil stream function",
			tool.ErrInvalidConfig,
		)
	}

	return InferOptionableStreamTool(
		registry,
		name,
		desc,
		func(
			ctx context.Context,
			input T,
			_ ...tool.Option,
		) (*schema.StreamReader[D], error) {
			return fn(ctx, input)
		},
		opts...,
	)
}

func InferOptionableStreamTool[T, D any](
	registry *structured.SchemaRegistry,
	name, desc string,
	fn OptionableStreamFunc[T, D],
	opts ...Option,
) (tool.StreamableTool, error) {
	if fn == nil {
		return nil, fmt.Errorf(
			"%w: nil stream function",
			tool.ErrInvalidConfig,
		)
	}

	core, err := inferCore[T](
		registry, name, desc, opts...,
	)

	if err != nil {
		return nil, err
	}

	return &streamableTool[T, D]{
		toolCore: core,
		fn:       fn,
	}, nil
}

func NewStreamTool[T, D any](
	info *schema.ToolInfo,
	fn StreamFunc[T, D],
) (tool.StreamableTool, error) {
	if fn == nil {
		return nil, fmt.Errorf(
			"%w: nil stream function",
			tool.ErrInvalidConfig,
		)
	}

	return newOptionableStreamTool(
		info,
		func(
			ctx context.Context,
			input T,
			_ ...tool.Option,
		) (*schema.StreamReader[D], error) {
			return fn(ctx, input)
		},
	)
}

func newOptionableStreamTool[T, D any](
	info *schema.ToolInfo,
	fn OptionableStreamFunc[T, D],
) (tool.StreamableTool, error) {
	if fn == nil {
		return nil, fmt.Errorf(
			"%w: nil stream function",
			tool.ErrInvalidConfig,
		)
	}

	core, err := newCore[T](info)

	if err != nil {
		return nil, err
	}

	return &streamableTool[T, D]{
		toolCore: core,
		fn:       fn,
	}, nil
}

func (s *streamableTool[T, D]) StreamableRun(
	ctx context.Context,
	arguments string,
	opts ...tool.Option,
) (*schema.StreamReader[string], error) {
	input, err := s.parseArguments(
		ctx, arguments,
	)
	if err != nil {
		return nil, err
	}

	upstream, err := s.fn(
		ctx, input, opts...,
	)

	if err != nil {
		if upstream != nil {
			upstream.Close()
		}

		return nil, fmt.Errorf(
			"%w: tool %q: %w",
			tool.ErrToolExecution,
			s.info.Name,
			err,
		)
	}

	if upstream == nil {
		return nil, fmt.Errorf(
			"%w: tool %q returned nil stream",
			tool.ErrToolExecution,
			s.info.Name,
		)
	}

	if err := ctx.Err(); err != nil {
		upstream.Close()
		return nil, err
	}

	return schema.StreamReaderWithConvert(
		upstream,
		func(output D) (string, error) {
			if err := ctx.Err(); err != nil {
				return "", err
			}

			return marshalString(output)
		},
	), nil
}
