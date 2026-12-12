package compose

const defaultMaxRunSteps = 100

type graphCompileOptions struct {
	maxRunSteps int
}

type GraphCompileOption func(*graphCompileOptions)

func WithMaxRunSteps(
	maxSteps int,
) GraphCompileOption {
	return func(opts *graphCompileOptions) {
		opts.maxRunSteps = maxSteps
	}
}
