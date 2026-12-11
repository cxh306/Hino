package parser

// Options contains the common call-time settings.
type Options struct {
	URI       string
	ExtraMeta map[string]any
}

// Option carries either a common setter or an implementation-specific setter.
type Option struct {
	apply             func(*Options)
	implSpecificOptFn any
}

func WithURI(uri string) Option { return Option{apply: func(o *Options) { o.URI = uri }} }
func WithExtraMeta(meta map[string]any) Option {
	return Option{apply: func(o *Options) { o.ExtraMeta = meta }}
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
