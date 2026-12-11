package model

import "hino/schema"

type Options struct {
	Temperature *float32
	Model       *string
	TopP        *float32
	MaxTokens   *int
	Stop        []string

	Tools            []*schema.ToolInfo
	ToolChoice       *schema.ToolChoice
	AllowedToolNames []string
}

type Option struct {
	apply             func(opts *Options)
	implSpecificOptFn any
}

func WithTemperature(temperature float32) Option {
	return Option{
		apply: func(opts *Options) {
			opts.Temperature = &temperature
		},
	}
}

func WithMaxTokens(maxTokens int) Option {
	return Option{
		apply: func(opts *Options) {
			opts.MaxTokens = &maxTokens
		},
	}
}

func WithModel(name string) Option {
	return Option{
		apply: func(opts *Options) {
			opts.Model = &name
		},
	}
}

func WithTopP(topP float32) Option {
	return Option{
		apply: func(opts *Options) {
			opts.TopP = &topP
		},
	}
}

func WithStop(stop []string) Option {
	return Option{
		apply: func(opts *Options) {
			opts.Stop = stop
		},
	}
}

func WrapImplSpecificOptFn[T any](
	optFn func(*T),
) Option {
	return Option{
		implSpecificOptFn: optFn,
	}
}

func GetCommonOptions(
	base *Options,
	opts ...Option,
) *Options {
	if base == nil {
		base = &Options{}
	}
	for _, opt := range opts {
		if opt.apply != nil {
			opt.apply(base)
		}
	}
	return base
}

func GetImplSpecificOptions[T any](
	base *T,
	opts ...Option,
) *T {
	if base == nil {
		base = new(T)
	}

	for _, opt := range opts {
		if opt.implSpecificOptFn == nil {
			continue
		}

		optFn, ok := opt.implSpecificOptFn.(func(*T))

		if ok && optFn != nil {
			optFn(base)
		}
	}

	return base
}

func WithTools(tools []*schema.ToolInfo) Option {
	if tools == nil {
		tools = []*schema.ToolInfo{}
	}
	return Option{
		apply: func(opts *Options) {
			opts.Tools = tools
		},
	}
}

func WithToolChoice(
	toolChoice schema.ToolChoice,
	allowedToolNames ...string,
) Option {
	return Option{
		apply: func(opts *Options) {
			opts.ToolChoice = &toolChoice
			opts.AllowedToolNames = allowedToolNames
		},
	}
}
