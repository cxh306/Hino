package compose

import (
	"context"
	"slices"
	"sync"

	"hino/framework/runnable"
)

func Parallel[I, O any](
	components ...runnable.Runnable[I, O],
) runnable.Runnable[I, []O] {
	components = slices.Clone(components)

	return runnable.RunnableFunc[I, []O](
		func(ctx context.Context, input I) ([]O, error) {
			if err := ctx.Err(); err != nil {
				return nil, err
			}

			childCtx, cancel := context.WithCancel(ctx)
			defer cancel()

			results := make([]O, len(components))

			var wg sync.WaitGroup
			var once sync.Once
			var firstErr error

			for index, component := range components {
				wg.Add(1)

				go func() {
					defer wg.Done()

					result, err := component.Invoke(childCtx, input)
					if err != nil {
						once.Do(func() {
							firstErr = err
							cancel()
						})
						return
					}

					results[index] = result
				}()
			}

			wg.Wait()

			if firstErr != nil {
				return nil, firstErr
			}

			if err := ctx.Err(); err != nil {
				return nil, err
			}

			return results, nil
		},
	)
}
