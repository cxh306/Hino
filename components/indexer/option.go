package indexer

import "hino/components/embedding"

// Options contains the common call-time settings.
type Options struct {
	Index      *string
	SubIndexes []string
	Embedding  embedding.Embedder
}

// Option carries either a common setter or an implementation-specific setter.
type Option struct {
	apply             func(*Options)
	implSpecificOptFn any
}

func WithIndex(index string) Option {
	return Option{apply: func(o *Options) { o.Index = &index }}
}

func WithSubIndexes(subIndexes []string) Option {
	return Option{apply: func(o *Options) { o.SubIndexes = subIndexes }}
}

func WithEmbedding(emb embedding.Embedder) Option {
	return Option{apply: func(o *Options) { o.Embedding = emb }}
}

// GetCommonOptions applies matching settings in order to base, allocating it when nil.
func GetCommonOptions(base *Options, opts ...Option) *Options {
	if base == nil {
		base = new(Options)
	}
	for _, opt := range opts {
		if opt.apply != nil {
			opt.apply(base)
		}
	}
	return base
}

func WrapImplSpecificOptFn[T any](fn func(*T)) Option {
	return Option{implSpecificOptFn: fn}
}

// GetImplSpecificOptions applies only setters with the matching parameter type.
func GetImplSpecificOptions[T any](base *T, opts ...Option) *T {
	if base == nil {
		base = new(T)
	}
	for _, opt := range opts {
		if fn, ok := opt.implSpecificOptFn.(func(*T)); ok && fn != nil {
			fn(base)
		}
	}
	return base
}
