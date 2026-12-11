package utils

import (
	"context"
	"fmt"

	"hino/components/structured"
	"hino/components/tool"
	"hino/schema"
)

type InvokeFunc[T, D any] func(
	ctx context.Context,
	input T,
) (D, error)

type OptionableInvokeFunc[T, D any] func(
	ctx context.Context,
	input T,
	opts ...tool.Option,
) (D, error)

type invokableTool[T, D any] struct {
	*toolCore[T]

	fn OptionableInvokeFunc[T, D]
}

var _ tool.InvokableTool = (*invokableTool[struct{}, struct{}])(nil)

func InferTool[T, D any](
	registry *structured.SchemaRegistry,
	name, desc string,
	fn InvokeFunc[T, D],
	opts ...Option,
) (tool.InvokableTool, error) {
	if fn == nil {
		return nil, fmt.Errorf(
			"%w: nil invoke function",
			tool.ErrInvalidConfig,
		)
	}

	return InferOptionableTool(
		registry,
		name,
		desc,
		func(
			ctx context.Context,
			input T,
			_ ...tool.Option,
		) (D, error) {
			return fn(ctx, input)
		},
		opts...,
	)
}

func InferOptionableTool[T, D any](
	registry *structured.SchemaRegistry,
	name, desc string,
	fn OptionableInvokeFunc[T, D],
	opts ...Option,
) (tool.InvokableTool, error) {
	if fn == nil {
		return nil, fmt.Errorf(
			"%w: nil invoke function",
			tool.ErrInvalidConfig,
		)
	}

	core, err := inferCore[T](
		registry, name, desc, opts...,
	)

	if err != nil {
		return nil, err
	}

	return &invokableTool[T, D]{
		toolCore: core,
		fn:       fn,
	}, nil
}

func NewTool[T, D any](
	info *schema.ToolInfo,
	fn InvokeFunc[T, D],
) (tool.InvokableTool, error) {
	if fn == nil {
		return nil, fmt.Errorf(
			"%w: nil invoke function",
			tool.ErrInvalidConfig,
		)
	}

	return newOptionableTool(
		info,
		func(
			ctx context.Context,
			input T,
			_ ...tool.Option,
		) (D, error) {
			return fn(ctx, input)
		},
	)
}

func newOptionableTool[T, D any](
	info *schema.ToolInfo,
	fn OptionableInvokeFunc[T, D],
) (tool.InvokableTool, error) {
	if fn == nil {
		return nil, fmt.Errorf(
			"%w: nil invoke function",
			tool.ErrInvalidConfig,
		)
	}

	core, err := newCore[T](info)

	if err != nil {
		return nil, err
	}

	return &invokableTool[T, D]{
		toolCore: core,
		fn:       fn,
	}, nil
}

func (i *invokableTool[T, D]) InvokableRun(
	ctx context.Context,
	arguments string,
	opts ...tool.Option,
) (string, error) {
	input, err := i.parseArguments(
		ctx, arguments,
	)
	if err != nil {
		return "", err
	}

	output, err := i.fn(
		ctx, input, opts...,
	)

	if err != nil {
		return "", fmt.Errorf(
			"%w: tool %q: %w",
			tool.ErrToolExecution,
			i.info.Name,
			err,
		)
	}

	if err := ctx.Err(); err != nil {
		return "", err
	}

	return marshalString(output)
}
