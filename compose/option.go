package compose

import (
	"fmt"
	"reflect"
)

type Option struct{}

func convertOption[TOption any](
	opts ...any,
) ([]TOption, error) {
	if len(opts) == 0 {
		return nil, nil
	}

	result := make([]TOption, len(opts))

	for i, opt := range opts {
		typed, ok := opt.(TOption)

		if !ok {
			return nil, fmt.Errorf(
				"unexpected component option type: expected %v, got %T",
				reflect.TypeFor[TOption](),
				opt,
			)
		}

		result[i] = typed
	}

	return result, nil
}
