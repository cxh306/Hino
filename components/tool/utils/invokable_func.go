package utils

import (
	"context"
	"fmt"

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

	core, err := inferCore[T](name, desc, opts...,
	)

	if err != nil {
		return nil, err
	}

	return &invokableTool[T, D]{
		toolCore: core,
		fn:       fn,
	}, nil
}

func NewTool[T, D any](info *schema.ToolInfo, fn InvokeFunc[T, D], opts ...Option) tool.InvokableTool {
	return newOptionableTool(info, func(ctx context.Context, input T, _ ...tool.Option) (D, error) {
		if fn == nil {
			var zero D
			return zero, fmt.Errorf("%w: nil invoke function", tool.ErrInvalidConfig)
		}
		return fn(ctx, input)
	}, opts...)
}
func newOptionableTool[T, D any](info *schema.ToolInfo, fn OptionableInvokeFunc[T, D], opts ...Option) tool.InvokableTool {
	return &invokableTool[T, D]{toolCore: newCore[T](info, opts...), fn: fn}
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
			i.name(),
			err,
		)
	}

	if err := ctx.Err(); err != nil {
		return "", err
	}

	return i.encode(ctx, output)
}
