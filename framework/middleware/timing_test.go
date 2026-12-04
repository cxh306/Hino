package middleware

import (
	"context"
	"errors"
	"testing"
	"time"

	"hino/framework/runnable"
)

func TestWithTiming(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	componentCalled := false
	handlerCalls := 0
	var receivedDuration time.Duration

	component := runnable.RunnableFunc[int, int](
		func(received context.Context, input int) (int, error) {
			componentCalled = true

			if received != ctx {
				t.Error("component received a different context")
			}

			return input * 2, nil
		},
	)

	wrapped := Wrap(
		component,
		WithTiming[int, int](
			func(
				received context.Context,
				duration time.Duration,
				err error,
			) {
				handlerCalls++
				receivedDuration = duration

				if received != ctx {
					t.Error("handler received a different context")
				}

				if !componentCalled {
					t.Error("handler called before component")
				}

				if err != nil {
					t.Errorf("unexpected error: %v", err)
				}
			},
		),
	)

	result, err := wrapped.Invoke(ctx, 21)
	if err != nil {
		t.Fatal(err)
	}

	if result != 42 {
		t.Fatalf("want 42, got %d", result)
	}

	if handlerCalls != 1 {
		t.Fatalf("want 1 handler call, got %d", handlerCalls)
	}

	if receivedDuration < 0 {
		t.Fatalf("unexpected duration: %v", receivedDuration)
	}
}

func TestWithTimingError(t *testing.T) {
	expectedErr := errors.New("component failed")

	handlerCalls := 0
	var receivedErr error

	component := runnable.RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			return 0, expectedErr
		},
	)

	wrapped := Wrap(
		component,
		WithTiming[int, int](
			func(
				ctx context.Context,
				duration time.Duration,
				err error,
			) {
				handlerCalls++
				receivedErr = err
			},
		),
	)

	result, err := wrapped.Invoke(context.Background(), 21)

	if !errors.Is(err, expectedErr) {
		t.Fatalf("want %v, got %v", expectedErr, err)
	}

	if !errors.Is(receivedErr, expectedErr) {
		t.Fatalf("handler received unexpected error: %v", receivedErr)
	}

	if handlerCalls != 1 {
		t.Fatalf("want 1 handler call, got %d", handlerCalls)
	}

	if result != 0 {
		t.Fatalf("want 0, got %d", result)
	}
}

func TestWithTimingNilHandler(t *testing.T) {
	component := runnable.RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			return input * 2, nil
		},
	)

	wrapped := Wrap(
		component,
		WithTiming[int, int](nil),
	)

	result, err := wrapped.Invoke(context.Background(), 21)
	if err != nil {
		t.Fatal(err)
	}

	if result != 42 {
		t.Fatalf("want 42, got %d", result)
	}
}

func TestWithTimingReusable(t *testing.T) {
	handlerCalls := 0

	component := runnable.RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			return input * 2, nil
		},
	)

	wrapped := Wrap(
		component,
		WithTiming[int, int](
			func(
				ctx context.Context,
				duration time.Duration,
				err error,
			) {
				handlerCalls++
			},
		),
	)

	for i := 0; i < 5; i++ {
		result, err := wrapped.Invoke(context.Background(), i)
		if err != nil {
			t.Fatal(err)
		}

		if result != i*2 {
			t.Fatalf("want %d, got %d", i*2, result)
		}
	}

	if handlerCalls != 5 {
		t.Fatalf("want 5 handler calls, got %d", handlerCalls)
	}
}
