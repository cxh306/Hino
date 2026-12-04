package compose

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"hino/framework/runnable"
)

func TestParallel(t *testing.T) {
	first := runnable.RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			return input * 2, nil
		},
	)

	second := runnable.RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			return input * 3, nil
		},
	)

	third := runnable.RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			return input * 4, nil
		},
	)

	component := Parallel(first, second, third)

	results, err := component.Invoke(context.Background(), 10)
	if err != nil {
		t.Fatal(err)
	}

	expected := []int{20, 30, 40}

	if !reflect.DeepEqual(results, expected) {
		t.Fatalf("want %v, got %v", expected, results)
	}
}

func TestParallelConcurrent(t *testing.T) {
	ctx, cancel := context.WithTimeout(
		context.Background(),
		3*time.Second,
	)
	defer cancel()

	firstStarted := make(chan struct{})
	secondStarted := make(chan struct{})

	first := runnable.RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			close(firstStarted)

			select {
			case <-secondStarted:
				return input * 2, nil

			case <-ctx.Done():
				return 0, ctx.Err()
			}
		},
	)

	second := runnable.RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			close(secondStarted)

			select {
			case <-firstStarted:
				return input * 3, nil

			case <-ctx.Done():
				return 0, ctx.Err()
			}
		},
	)

	component := Parallel(first, second)

	results, err := component.Invoke(ctx, 10)
	if err != nil {
		t.Fatal(err)
	}

	expected := []int{20, 30}

	if !reflect.DeepEqual(results, expected) {
		t.Fatalf("want %v, got %v", expected, results)
	}
}

func TestParallelOrder(t *testing.T) {
	ctx, cancel := context.WithTimeout(
		context.Background(),
		3*time.Second,
	)
	defer cancel()

	secondCompleted := make(chan struct{})
	thirdCompleted := make(chan struct{})

	first := runnable.RunnableFunc[int, string](
		func(ctx context.Context, input int) (string, error) {
			select {
			case <-secondCompleted:
				return "first", nil

			case <-ctx.Done():
				return "", ctx.Err()
			}
		},
	)

	second := runnable.RunnableFunc[int, string](
		func(ctx context.Context, input int) (string, error) {
			select {
			case <-thirdCompleted:
				close(secondCompleted)
				return "second", nil

			case <-ctx.Done():
				return "", ctx.Err()
			}
		},
	)

	third := runnable.RunnableFunc[int, string](
		func(ctx context.Context, input int) (string, error) {
			close(thirdCompleted)
			return "third", nil
		},
	)

	component := Parallel(first, second, third)

	results, err := component.Invoke(ctx, 10)
	if err != nil {
		t.Fatal(err)
	}

	expected := []string{"first", "second", "third"}

	if !reflect.DeepEqual(results, expected) {
		t.Fatalf("want %v, got %v", expected, results)
	}
}

func TestParallelError(t *testing.T) {
	expectedErr := errors.New("component failed")

	first := runnable.RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			return input * 2, nil
		},
	)

	second := runnable.RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			return 0, expectedErr
		},
	)

	component := Parallel(first, second)

	results, err := component.Invoke(context.Background(), 10)

	if !errors.Is(err, expectedErr) {
		t.Fatalf("want %v, got %v", expectedErr, err)
	}

	if results != nil {
		t.Fatalf("expected nil results, got %v", results)
	}
}

func TestParallelCancelSibling(t *testing.T) {
	ctx, cancel := context.WithTimeout(
		context.Background(),
		3*time.Second,
	)
	defer cancel()

	expectedErr := errors.New("second component failed")

	firstStarted := make(chan struct{})
	firstExited := make(chan struct{})

	first := runnable.RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			close(firstStarted)
			defer close(firstExited)

			<-ctx.Done()

			return 0, ctx.Err()
		},
	)

	second := runnable.RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			select {
			case <-firstStarted:
				return 0, expectedErr

			case <-ctx.Done():
				return 0, ctx.Err()
			}
		},
	)

	component := Parallel(first, second)

	results, err := component.Invoke(ctx, 10)

	if !errors.Is(err, expectedErr) {
		t.Fatalf("want %v, got %v", expectedErr, err)
	}

	if results != nil {
		t.Fatal("expected nil results")
	}

	select {
	case <-firstExited:
	default:
		t.Fatal("first component has not exited")
	}

	if ctx.Err() != nil {
		t.Fatal("parent context should not be canceled")
	}
}

func TestParallelContext(t *testing.T) {
	t.Run("cancel during execution", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(
			context.Background(),
			3*time.Second,
		)
		defer cancel()

		started := make(chan struct{})

		first := runnable.RunnableFunc[int, int](
			func(ctx context.Context, input int) (int, error) {
				close(started)

				<-ctx.Done()

				return 0, ctx.Err()
			},
		)

		second := runnable.RunnableFunc[int, int](
			func(ctx context.Context, input int) (int, error) {
				select {
				case <-started:
					cancel()
					return input, nil

				case <-ctx.Done():
					return 0, ctx.Err()
				}
			},
		)

		component := Parallel(first, second)

		results, err := component.Invoke(ctx, 10)

		if !errors.Is(err, context.Canceled) {
			t.Fatalf("want context.Canceled, got %v", err)
		}

		if results != nil {
			t.Fatal("expected nil results")
		}
	})

	t.Run("component ignores cancellation", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		first := runnable.RunnableFunc[int, int](
			func(ctx context.Context, input int) (int, error) {
				cancel()
				return input, nil
			},
		)

		component := Parallel(first)

		results, err := component.Invoke(ctx, 10)

		if !errors.Is(err, context.Canceled) {
			t.Fatalf("want context.Canceled, got %v", err)
		}

		if results != nil {
			t.Fatal("expected nil results")
		}
	})

	t.Run("already canceled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		called := false

		first := runnable.RunnableFunc[int, int](
			func(ctx context.Context, input int) (int, error) {
				called = true
				return input, nil
			},
		)

		component := Parallel(first)

		results, err := component.Invoke(ctx, 10)

		if !errors.Is(err, context.Canceled) {
			t.Fatalf("want context.Canceled, got %v", err)
		}

		if called {
			t.Fatal("component should not be called")
		}

		if results != nil {
			t.Fatal("expected nil results")
		}
	})
}

func TestParallelEmpty(t *testing.T) {
	component := Parallel[int, int]()

	results, err := component.Invoke(context.Background(), 10)
	if err != nil {
		t.Fatal(err)
	}

	if results == nil || len(results) != 0 {
		t.Fatalf("expected empty slice, got %v", results)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	results, err = component.Invoke(ctx, 10)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("want context.Canceled, got %v", err)
	}

	if results != nil {
		t.Fatal("expected nil results")
	}
}

func TestParallelReusable(t *testing.T) {
	first := runnable.RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			return input * 2, nil
		},
	)

	second := runnable.RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			return input * 3, nil
		},
	)

	component := Parallel(first, second)

	tests := []struct {
		input int
		want  []int
	}{
		{input: 1, want: []int{2, 3}},
		{input: 10, want: []int{20, 30}},
		{input: 0, want: []int{0, 0}},
		{input: -5, want: []int{-10, -15}},
	}

	for _, tt := range tests {
		results, err := component.Invoke(
			context.Background(),
			tt.input,
		)
		if err != nil {
			t.Fatal(err)
		}

		if !reflect.DeepEqual(results, tt.want) {
			t.Fatalf("want %v, got %v", tt.want, results)
		}
	}
}

func TestParallelComposition(t *testing.T) {
	first := runnable.RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			return input * 2, nil
		},
	)

	second := runnable.RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			return input * 3, nil
		},
	)

	merge := runnable.RunnableFunc[[]int, int](
		func(ctx context.Context, input []int) (int, error) {
			sum := 0

			for _, value := range input {
				sum += value
			}

			return sum, nil
		},
	)

	component := Then(
		Parallel(first, second),
		merge,
	)

	result, err := component.Invoke(context.Background(), 10)
	if err != nil {
		t.Fatal(err)
	}

	if result != 50 {
		t.Fatalf("want 50, got %d", result)
	}
}

func TestParallelCloneComponents(t *testing.T) {
	first := runnable.RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			return input * 2, nil
		},
	)

	second := runnable.RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			return input * 3, nil
		},
	)

	components := []runnable.Runnable[int, int]{
		first,
		second,
	}

	component := Parallel(components...)

	components[0] = second

	results, err := component.Invoke(context.Background(), 10)
	if err != nil {
		t.Fatal(err)
	}

	expected := []int{20, 30}

	if !reflect.DeepEqual(results, expected) {
		t.Fatalf("want %v, got %v", expected, results)
	}
}
