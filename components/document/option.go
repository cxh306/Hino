package document

import "hino/components/document/parser"

type LoaderOptions struct{ ParserOptions []parser.Option }
type LoaderOption struct {
	apply             func(*LoaderOptions)
	implSpecificOptFn any
}

func WithParserOptions(opts ...parser.Option) LoaderOption {
	return LoaderOption{apply: func(o *LoaderOptions) { o.ParserOptions = opts }}
}
func GetLoaderCommonOptions(base *LoaderOptions, opts ...LoaderOption) *LoaderOptions {
	if base == nil {
		base = new(LoaderOptions)
	}
	for _, opt := range opts {
		if opt.apply != nil {
			opt.apply(base)
		}
	}
	return base
}
func WrapLoaderImplSpecificOptFn[T any](fn func(*T)) LoaderOption {
	return LoaderOption{implSpecificOptFn: fn}
}
func GetLoaderImplSpecificOptions[T any](base *T, opts ...LoaderOption) *T {
	if base == nil {
		base = new(T)
	}
	for _, o := range opts {
		if fn, ok := o.implSpecificOptFn.(func(*T)); ok && fn != nil {
			fn(base)
		}
	}
	return base
}

type TransformerOption struct{ implSpecificOptFn any }

func WrapTransformerImplSpecificOptFn[T any](fn func(*T)) TransformerOption {
	return TransformerOption{implSpecificOptFn: fn}
}
func GetTransformerImplSpecificOptions[T any](base *T, opts ...TransformerOption) *T {
	if base == nil {
		base = new(T)
	}
	for _, o := range opts {
		if fn, ok := o.implSpecificOptFn.(func(*T)); ok && fn != nil {
			fn(base)
		}
	}
	return base
}
