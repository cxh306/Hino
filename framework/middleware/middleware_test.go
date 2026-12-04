package middleware

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"hino/framework/runnable"
)

func TestWrap(t *testing.T) {
	component := runnable.RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			return input * 2, nil
		},
	)

	increment := Middleware[int, int](
		func(next runnable.Runnable[int, int]) runnable.Runnable[int, int] {
			return runnable.RunnableFunc[int, int](
				func(ctx context.Context, input int) (int, error) {
					result, err := next.Invoke(ctx, input)
					if err != nil {
						return 0, err
					}

					return result + 1, nil
				},
			)
		},
	)

	wrapped := Wrap(component, increment)

	result, err := wrapped.Invoke(context.Background(), 21)
	if err != nil {
		t.Fatal(err)
	}

	if result != 43 {
		t.Fatalf("want 43, got %d", result)
	}
}

func TestWrapOrder(t *testing.T) {
	var records []string

	component := runnable.RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			records = append(records, "component")
			return input, nil
		},
	)

	newMiddleware := func(name string) Middleware[int, int] {
		return func(
			next runnable.Runnable[int, int],
		) runnable.Runnable[int, int] {
			return runnable.RunnableFunc[int, int](
				func(ctx context.Context, input int) (int, error) {
					records = append(records, name+".before")

					result, err := next.Invoke(ctx, input)

					records = append(records, name+".after")

					return result, err
				},
			)
		}
	}

	wrapped := Wrap(
		component,
		newMiddleware("A"),
		newMiddleware("B"),
		newMiddleware("C"),
	)

	result, err := wrapped.Invoke(context.Background(), 21)
	if err != nil {
		t.Fatal(err)
	}

	if result != 21 {
		t.Fatalf("want 21, got %d", result)
	}

	expected := []string{
		"A.before",
		"B.before",
		"C.before",
		"component",
		"C.after",
		"B.after",
		"A.after",
	}

	if !reflect.DeepEqual(records, expected) {
		t.Fatalf("want %v, got %v", expected, records)
	}
}

func TestWrapEmpty(t *testing.T) {
	component := runnable.RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			return input * 2, nil
		},
	)

	wrapped := Wrap(component)

	result, err := wrapped.Invoke(context.Background(), 21)
	if err != nil {
		t.Fatal(err)
	}

	if result != 42 {
		t.Fatalf("want 42, got %d", result)
	}
}

func TestWrapError(t *testing.T) {
	expectedErr := errors.New("component failed")

	component := runnable.RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			return 0, expectedErr
		},
	)

	var records []string

	observer := Middleware[int, int](
		func(next runnable.Runnable[int, int]) runnable.Runnable[int, int] {
			return runnable.RunnableFunc[int, int](
				func(ctx context.Context, input int) (int, error) {
					records = append(records, "before")

					result, err := next.Invoke(ctx, input)

					records = append(records, "after")

					return result, err
				},
			)
		},
	)

	wrapped := Wrap(component, observer)

	result, err := wrapped.Invoke(context.Background(), 21)

	if !errors.Is(err, expectedErr) {
		t.Fatalf("want %v, got %v", expectedErr, err)
	}

	if result != 0 {
		t.Fatalf("want 0, got %d", result)
	}

	expected := []string{"before", "after"}

	if !reflect.DeepEqual(records, expected) {
		t.Fatalf("want %v, got %v", expected, records)
	}
}

func TestWrapShortCircuit(t *testing.T) {
	expectedErr := errors.New("permission denied")
	called := false

	component := runnable.RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			called = true
			return input, nil
		},
	)

	reject := Middleware[int, int](
		func(next runnable.Runnable[int, int]) runnable.Runnable[int, int] {
			return runnable.RunnableFunc[int, int](
				func(ctx context.Context, input int) (int, error) {
					return 0, expectedErr
				},
			)
		},
	)

	wrapped := Wrap(component, reject)

	_, err := wrapped.Invoke(context.Background(), 21)

	if !errors.Is(err, expectedErr) {
		t.Fatalf("want %v, got %v", expectedErr, err)
	}

	if called {
		t.Fatal("component should not be called")
	}
}
