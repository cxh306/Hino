package middleware

import (
	"context"
	"errors"
	"testing"

	"hino/framework/runnable"
)

func TestWithFallbackPrimarySuccess(t *testing.T) {
	fallbackCalls := 0

	primary := runnable.RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			return input * 2, nil
		},
	)

	backup := runnable.RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			fallbackCalls++
			return input * 3, nil
		},
	)

	wrapped := Wrap(
		primary,
		WithFallback(
			backup,
			func(err error) bool {
				return true
			},
		),
	)

	result, err := wrapped.Invoke(context.Background(), 21)
	if err != nil {
		t.Fatal(err)
	}

	if result != 42 {
		t.Fatalf("want 42, got %d", result)
	}

	if fallbackCalls != 0 {
		t.Fatal("fallback should not be called")
	}
}

func TestWithFallbackSuccess(t *testing.T) {
	expectedErr := errors.New("primary unavailable")

	primaryCalls := 0
	fallbackCalls := 0

	primary := runnable.RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			primaryCalls++
			return 0, expectedErr
		},
	)

	backup := runnable.RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			fallbackCalls++
			return input * 3, nil
		},
	)

	wrapped := Wrap(
		primary,
		WithFallback(
			backup,
			func(err error) bool {
				return errors.Is(err, expectedErr)
			},
		),
	)

	result, err := wrapped.Invoke(context.Background(), 21)
	if err != nil {
		t.Fatal(err)
	}

	if result != 63 {
		t.Fatalf("want 63, got %d", result)
	}

	if primaryCalls != 1 {
		t.Fatalf("want 1 primary call, got %d", primaryCalls)
	}

	if fallbackCalls != 1 {
		t.Fatalf("want 1 fallback call, got %d", fallbackCalls)
	}
}

func TestWithFallbackBothFailed(t *testing.T) {
	primaryErr := errors.New("primary unavailable")
	fallbackErr := errors.New("backup unavailable")

	primary := runnable.RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			return -1, primaryErr
		},
	)

	backup := runnable.RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			return -2, fallbackErr
		},
	)

	wrapped := Wrap(
		primary,
		WithFallback(
			backup,
			func(err error) bool {
				return true
			},
		),
	)

	result, err := wrapped.Invoke(context.Background(), 21)

	if !errors.Is(err, primaryErr) {
		t.Fatalf("primary error was lost: %v", err)
	}

	if !errors.Is(err, fallbackErr) {
		t.Fatalf("fallback error was lost: %v", err)
	}

	if result != -2 {
		t.Fatalf("want -2, got %d", result)
	}
}

func TestWithFallbackRejected(t *testing.T) {
	expectedErr := errors.New("invalid request")

	tests := []struct {
		name      string
		predicate func(error) bool
	}{
		{
			name: "rejected",
			predicate: func(err error) bool {
				return false
			},
		},
		{
			name:      "nil predicate",
			predicate: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fallbackCalls := 0

			primary := runnable.RunnableFunc[int, int](
				func(ctx context.Context, input int) (int, error) {
					return -1, expectedErr
				},
			)

			backup := runnable.RunnableFunc[int, int](
				func(ctx context.Context, input int) (int, error) {
					fallbackCalls++
					return input, nil
				},
			)

			wrapped := Wrap(
				primary,
				WithFallback(backup, tt.predicate),
			)

			result, err := wrapped.Invoke(
				context.Background(),
				21,
			)

			if !errors.Is(err, expectedErr) {
				t.Fatalf("want %v, got %v", expectedErr, err)
			}

			if result != -1 {
				t.Fatalf("want -1, got %d", result)
			}

			if fallbackCalls != 0 {
				t.Fatal("fallback should not be called")
			}
		})
	}
}

func TestWithFallbackCanceled(t *testing.T) {
	t.Run("already canceled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		primaryCalled := false
		fallbackCalled := false

		primary := runnable.RunnableFunc[int, int](
			func(ctx context.Context, input int) (int, error) {
				primaryCalled = true
				return input, nil
			},
		)

		backup := runnable.RunnableFunc[int, int](
			func(ctx context.Context, input int) (int, error) {
				fallbackCalled = true
				return input, nil
			},
		)

		wrapped := Wrap(
			primary,
			WithFallback(
				backup,
				func(err error) bool {
					return true
				},
			),
		)

		_, err := wrapped.Invoke(ctx, 21)

		if !errors.Is(err, context.Canceled) {
			t.Fatalf("want context.Canceled, got %v", err)
		}

		if primaryCalled || fallbackCalled {
			t.Fatal("no component should be called")
		}
	})

	t.Run("canceled during primary execution", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		fallbackCalled := false

		primary := runnable.RunnableFunc[int, int](
			func(ctx context.Context, input int) (int, error) {
				cancel()
				return 0, ctx.Err()
			},
		)

		backup := runnable.RunnableFunc[int, int](
			func(ctx context.Context, input int) (int, error) {
				fallbackCalled = true
				return input, nil
			},
		)

		wrapped := Wrap(
			primary,
			WithFallback(
				backup,
				func(err error) bool {
					return true
				},
			),
		)

		_, err := wrapped.Invoke(ctx, 21)

		if !errors.Is(err, context.Canceled) {
			t.Fatalf("want context.Canceled, got %v", err)
		}

		if fallbackCalled {
			t.Fatal("fallback should not be called")
		}
	})
}

func TestWithFallbackInput(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	expectedInput := "original input"
	expectedErr := errors.New("primary failed")

	primary := runnable.RunnableFunc[string, string](
		func(
			received context.Context,
			input string,
		) (string, error) {
			if received != ctx {
				t.Error("primary received a different context")
			}

			if input != expectedInput {
				t.Errorf("unexpected primary input: %q", input)
			}

			return "partial result", expectedErr
		},
	)

	backup := runnable.RunnableFunc[string, string](
		func(
			received context.Context,
			input string,
		) (string, error) {
			if received != ctx {
				t.Error("fallback received a different context")
			}

			if input != expectedInput {
				t.Errorf("unexpected fallback input: %q", input)
			}

			return "backup result", nil
		},
	)

	wrapped := Wrap(
		primary,
		WithFallback(
			backup,
			func(err error) bool {
				return true
			},
		),
	)

	result, err := wrapped.Invoke(ctx, expectedInput)
	if err != nil {
		t.Fatal(err)
	}

	if result != "backup result" {
		t.Fatalf("unexpected result: %q", result)
	}
}

func TestRetryAndFallback(t *testing.T) {
	expectedErr := errors.New("primary unavailable")

	primaryCalls := 0
	fallbackCalls := 0

	primary := runnable.RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			primaryCalls++
			return 0, expectedErr
		},
	)

	backup := runnable.RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			fallbackCalls++

			if primaryCalls != 3 {
				t.Errorf(
					"fallback triggered before retries exhausted: %d",
					primaryCalls,
				)
			}

			return input * 3, nil
		},
	)

	wrapped := Wrap(
		primary,
		WithFallback(
			backup,
			func(err error) bool {
				return errors.Is(err, expectedErr)
			},
		),
		WithRetry[int, int](RetryConfig{
			MaxAttempts: 3,
			ShouldRetry: func(err error) bool {
				return errors.Is(err, expectedErr)
			},
		}),
	)

	result, err := wrapped.Invoke(context.Background(), 21)
	if err != nil {
		t.Fatal(err)
	}

	if result != 63 {
		t.Fatalf("want 63, got %d", result)
	}

	if primaryCalls != 3 {
		t.Fatalf("want 3 primary calls, got %d", primaryCalls)
	}

	if fallbackCalls != 1 {
		t.Fatalf("want 1 fallback call, got %d", fallbackCalls)
	}
}
