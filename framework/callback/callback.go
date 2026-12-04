package callback

import "context"

type Callback func(
	ctx context.Context,
	event Event,
)

func dispatch(
	ctx context.Context,
	event Event,
	callbacks []Callback,
) {
	for _, callback := range callbacks {
		if callback == nil {
			continue
		}

		callback(ctx, event)
	}
}
