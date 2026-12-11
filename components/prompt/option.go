package prompt

type Option struct {
	implSpecificOptFn any
}

func WrapImplSpecificOptFn[T any](
	optFn func(*T),
) Option {
	return Option{
		implSpecificOptFn: optFn,
	}
}

func GetImplSpecificOptions[T any](
	base *T,
	opts ...Option,
) *T {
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
