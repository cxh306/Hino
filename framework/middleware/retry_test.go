package middleware

import (
	"context"
	"errors"
	"testing"
	"time"

	"hino/framework/runnable"
)

func TestWithRetrySuccess(t *testing.T) {
	calls := 0

	component := runnable.RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			calls++
			return input * 2, nil
		},
	)

	wrapped := Wrap(
		component,
		WithRetry[int, int](RetryConfig{
			MaxAttempts: 3,
			ShouldRetry: func(err error) bool {
				return true
			},
		}),
	)

	result, err := wrapped.Invoke(context.Background(), 21)
	if err != nil {
		t.Fatal(err)
	}

	if result != 42 {
		t.Fatalf("want 42, got %d", result)
	}

	if calls != 1 {
		t.Fatalf("want 1 call, got %d", calls)
	}
}

func TestWithRetryEventuallySuccess(t *testing.T) {
	expectedErr := errors.New("temporary failure")
	calls := 0

	component := runnable.RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			calls++

			if calls < 3 {
				return 0, expectedErr
			}

			return input * 2, nil
		},
	)

	wrapped := Wrap(
		component,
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

	if result != 42 {
		t.Fatalf("want 42, got %d", result)
	}

	if calls != 3 {
		t.Fatalf("want 3 calls, got %d", calls)
	}
}

func TestWithRetryExhausted(t *testing.T) {
	firstErr := errors.New("first failure")
	lastErr := errors.New("last failure")

	calls := 0

	component := runnable.RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			calls++

			if calls < 3 {
				return -1, firstErr
			}

			return -3, lastErr
		},
	)

	wrapped := Wrap(
		component,
		WithRetry[int, int](RetryConfig{
			MaxAttempts: 3,
			ShouldRetry: func(err error) bool {
				return true
			},
		}),
	)

	result, err := wrapped.Invoke(context.Background(), 21)

	if !errors.Is(err, lastErr) {
		t.Fatalf("want %v, got %v", lastErr, err)
	}

	if result != -3 {
		t.Fatalf("want -3, got %d", result)
	}

	if calls != 3 {
		t.Fatalf("want 3 calls, got %d", calls)
	}
}

func TestWithRetryNonRetryable(t *testing.T) {
	expectedErr := errors.New("invalid request")
	calls := 0

	component := runnable.RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			calls++
			return -1, expectedErr
		},
	)

	wrapped := Wrap(
		component,
		WithRetry[int, int](RetryConfig{
			MaxAttempts: 3,
			ShouldRetry: func(err error) bool {
				return false
			},
		}),
	)

	result, err := wrapped.Invoke(context.Background(), 21)

	if !errors.Is(err, expectedErr) {
		t.Fatalf("want %v, got %v", expectedErr, err)
	}

	if result != -1 {
		t.Fatalf("want -1, got %d", result)
	}

	if calls != 1 {
		t.Fatalf("want 1 call, got %d", calls)
	}
}

func TestWithRetryNilPredicate(t *testing.T) {
	expectedErr := errors.New("component failed")
	calls := 0

	component := runnable.RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			calls++
			return 0, expectedErr
		},
	)

	wrapped := Wrap(
		component,
		WithRetry[int, int](RetryConfig{
			MaxAttempts: 3,
		}),
	)

	_, err := wrapped.Invoke(context.Background(), 21)

	if !errors.Is(err, expectedErr) {
		t.Fatalf("want %v, got %v", expectedErr, err)
	}

	if calls != 1 {
		t.Fatalf("want 1 call, got %d", calls)
	}
}

func TestWithRetryCanceled(t *testing.T) {
	t.Run("already canceled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		calls := 0

		component := runnable.RunnableFunc[int, int](
			func(ctx context.Context, input int) (int, error) {
				calls++
				return input, nil
			},
		)

		wrapped := Wrap(
			component,
			WithRetry[int, int](RetryConfig{
				MaxAttempts: 3,
				ShouldRetry: func(err error) bool {
					return true
				},
			}),
		)

		_, err := wrapped.Invoke(ctx, 21)

		if !errors.Is(err, context.Canceled) {
			t.Fatalf("want context.Canceled, got %v", err)
		}

		if calls != 0 {
			t.Fatalf("want 0 calls, got %d", calls)
		}
	})

	t.Run("canceled during execution", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		calls := 0

		component := runnable.RunnableFunc[int, int](
			func(ctx context.Context, input int) (int, error) {
				calls++
				cancel()

				return 0, ctx.Err()
			},
		)

		wrapped := Wrap(
			component,
			WithRetry[int, int](RetryConfig{
				MaxAttempts: 3,
				ShouldRetry: func(err error) bool {
					return true
				},
			}),
		)

		_, err := wrapped.Invoke(ctx, 21)

		if !errors.Is(err, context.Canceled) {
			t.Fatalf("want context.Canceled, got %v", err)
		}

		if calls != 1 {
			t.Fatalf("want 1 call, got %d", calls)
		}
	})
}

func TestWithRetryBackoffCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	expectedErr := errors.New("temporary failure")

	started := make(chan struct{})
	done := make(chan error, 1)

	calls := 0

	component := runnable.RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			calls++
			return 0, expectedErr
		},
	)

	wrapped := Wrap(
		component,
		WithRetry[int, int](RetryConfig{
			MaxAttempts: 3,
			Backoff:     10 * time.Second,
			ShouldRetry: func(err error) bool {
				if calls == 1 {
					close(started)
				}

				return true
			},
		}),
	)

	go func() {
		_, err := wrapped.Invoke(ctx, 21)
		done <- err
	}()

	select {
	case <-started:
		cancel()

	case <-time.After(3 * time.Second):
		t.Fatal("retry did not start")
	}

	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("want context.Canceled, got %v", err)
		}

	case <-time.After(3 * time.Second):
		t.Fatal("retry did not respond to cancellation")
	}

	if calls != 1 {
		t.Fatalf("want 1 call, got %d", calls)
	}
}

func TestWithRetryInvalidConfig(t *testing.T) {
	tests := []struct {
		name   string
		config RetryConfig
	}{
		{
			name: "zero attempts",
			config: RetryConfig{
				MaxAttempts: 0,
			},
		},
		{
			name: "negative attempts",
			config: RetryConfig{
				MaxAttempts: -1,
			},
		},
		{
			name: "negative backoff",
			config: RetryConfig{
				MaxAttempts: 3,
				Backoff:     -time.Second,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			called := false

			component := runnable.RunnableFunc[int, int](
				func(ctx context.Context, input int) (int, error) {
					called = true
					return input, nil
				},
			)

			wrapped := Wrap(
				component,
				WithRetry[int, int](tt.config),
			)

			result, err := wrapped.Invoke(
				context.Background(),
				21,
			)

			if !errors.Is(err, ErrInvalidRetryConfig) {
				t.Fatalf("want ErrInvalidRetryConfig, got %v", err)
			}

			if called {
				t.Fatal("component should not be called")
			}

			if result != 0 {
				t.Fatalf("want 0, got %d", result)
			}
		})
	}
}

func TestWithRetryReusable(t *testing.T) {
	expectedErr := errors.New("temporary failure")

	calls := 0

	component := runnable.RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			calls++

			if calls%3 != 0 {
				return 0, expectedErr
			}

			return input * 2, nil
		},
	)

	wrapped := Wrap(
		component,
		WithRetry[int, int](RetryConfig{
			MaxAttempts: 3,
			ShouldRetry: func(err error) bool {
				return true
			},
		}),
	)

	for i := 1; i <= 5; i++ {
		result, err := wrapped.Invoke(context.Background(), i)
		if err != nil {
			t.Fatal(err)
		}

		if result != i*2 {
			t.Fatalf("want %d, got %d", i*2, result)
		}

		if calls != i*3 {
			t.Fatalf("want %d calls, got %d", i*3, calls)
		}
	}
}

func TestWithRetryBackoff(t *testing.T) {
	backoff := 5 * time.Millisecond
	expectedErr := errors.New("temporary failure")

	var failedAt time.Time
	calls := 0

	component := runnable.RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			calls++

			if calls == 1 {
				failedAt = time.Now()
				return 0, expectedErr
			}

			if time.Since(failedAt) < backoff {
				t.Error("backoff was not respected")
			}

			return input, nil
		},
	)

	wrapped := Wrap(
		component,
		WithRetry[int, int](RetryConfig{
			MaxAttempts: 2,
			Backoff:     backoff,
			ShouldRetry: func(err error) bool {
				return true
			},
		}),
	)

	result, err := wrapped.Invoke(context.Background(), 21)
	if err != nil {
		t.Fatal(err)
	}

	if result != 21 || calls != 2 {
		t.Fatalf("unexpected result: %d, calls: %d", result, calls)
	}
}
