package runnable

import (
	"context"
	"errors"
	"strconv"
	"testing"
)

var _ Runnable[int, int] = RunnableFunc[int, int](nil)

func TestRunnableFunc(t *testing.T) {
	var component Runnable[int, int] = RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			return input * 2, nil
		},
	)

	result, err := component.Invoke(
		context.Background(),
		21,
	)
	if err != nil {
		t.Fatal(err)
	}

	if result != 42 {
		t.Fatalf("want 42, got %d", result)
	}
}

func TestRunnableFuncError(t *testing.T) {
	expectedErr := errors.New("execution failed")

	component := RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			return 0, expectedErr
		},
	)

	_, err := component.Invoke(
		context.Background(),
		21,
	)

	if !errors.Is(err, expectedErr) {
		t.Fatalf("want %v, got %v", expectedErr, err)
	}
}

func TestRunnableFuncContext(t *testing.T) {
	ctx, cancel := context.WithCancel(
		context.Background(),
	)
	defer cancel()

	called := false

	component := RunnableFunc[int, int](
		func(received context.Context, input int) (int, error) {
			called = true

			if received != ctx {
				t.Error("context was not preserved")
			}

			if err := received.Err(); err != nil {
				return 0, err
			}

			return input, nil
		},
	)

	cancel()

	_, err := component.Invoke(ctx, 21)

	if !called {
		t.Fatal("underlying function was not called")
	}

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("want context.Canceled, got %v", err)
	}
}

func TestRunnableFuncDifferentTypes(t *testing.T) {
	var component Runnable[string, int] = RunnableFunc[string, int](
		func(ctx context.Context, input string) (int, error) {
			return strconv.Atoi(input)
		},
	)

	result, err := component.Invoke(
		context.Background(),
		"42",
	)
	if err != nil {
		t.Fatal(err)
	}

	if result != 42 {
		t.Fatalf("want 42, got %d", result)
	}
}
