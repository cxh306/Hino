package retriever

import "hino/components/embedding"

// Options contains the common call-time settings.
type Options struct {
	Index          *string
	SubIndex       *string
	TopK           *int
	ScoreThreshold *float64
	Embedding      embedding.Embedder
	DSLInfo        map[string]any
}

// Option carries either a common setter or an implementation-specific setter.
type Option struct {
	apply             func(*Options)
	implSpecificOptFn any
}

func WithIndex(index string) Option {
	return Option{apply: func(o *Options) { o.Index = &index }}
}

func WithSubIndex(subIndex string) Option {
	return Option{apply: func(o *Options) { o.SubIndex = &subIndex }}
}

func WithTopK(topK int) Option {
	return Option{apply: func(o *Options) { o.TopK = &topK }}
}

func WithScoreThreshold(threshold float64) Option {
	return Option{apply: func(o *Options) { o.ScoreThreshold = &threshold }}
}

func WithEmbedding(emb embedding.Embedder) Option {
	return Option{apply: func(o *Options) { o.Embedding = emb }}
}

func WithDSLInfo(dsl map[string]any) Option {
	return Option{apply: func(o *Options) { o.DSLInfo = dsl }}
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
