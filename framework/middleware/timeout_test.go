package middleware

import (
	"context"
	"errors"
	"testing"
	"time"

	"hino/framework/runnable"
)

func TestWithTimeout(t *testing.T) {
	ctx, cancel := context.WithTimeout(
		context.Background(),
		3*time.Second,
	)
	defer cancel()

	component := runnable.RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			<-ctx.Done()
			return 0, ctx.Err()
		},
	)

	wrapped := Wrap(
		component,
		WithTimeout[int, int](10*time.Millisecond),
	)

	result, err := wrapped.Invoke(ctx, 21)

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("want context.DeadlineExceeded, got %v", err)
	}

	if result != 0 {
		t.Fatalf("want 0, got %d", result)
	}

	if ctx.Err() != nil {
		t.Fatal("parent context should not be canceled")
	}
}

func TestWithTimeoutSuccess(t *testing.T) {
	component := runnable.RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			if _, ok := ctx.Deadline(); !ok {
				t.Error("expected context deadline")
			}

			if err := ctx.Err(); err != nil {
				return 0, err
			}

			return input * 2, nil
		},
	)

	wrapped := Wrap(
		component,
		WithTimeout[int, int](time.Second),
	)

	result, err := wrapped.Invoke(context.Background(), 21)
	if err != nil {
		t.Fatal(err)
	}

	if result != 42 {
		t.Fatalf("want 42, got %d", result)
	}
}

func TestWithTimeoutInvalid(t *testing.T) {
	tests := []struct {
		name    string
		timeout time.Duration
	}{
		{
			name:    "zero",
			timeout: 0,
		},
		{
			name:    "negative",
			timeout: -time.Second,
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
				WithTimeout[int, int](tt.timeout),
			)

			result, err := wrapped.Invoke(
				context.Background(),
				21,
			)

			if !errors.Is(err, ErrInvalidTimeout) {
				t.Fatalf("want ErrInvalidTimeout, got %v", err)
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

func TestWithTimeoutParentContext(t *testing.T) {
	t.Run("parent canceled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(
			context.Background(),
		)
		cancel()

		component := runnable.RunnableFunc[int, int](
			func(ctx context.Context, input int) (int, error) {
				<-ctx.Done()
				return 0, ctx.Err()
			},
		)

		wrapped := Wrap(
			component,
			WithTimeout[int, int](time.Second),
		)

		_, err := wrapped.Invoke(ctx, 21)

		if !errors.Is(err, context.Canceled) {
			t.Fatalf("want context.Canceled, got %v", err)
		}
	})

	t.Run("parent deadline", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(
			context.Background(),
			time.Second,
		)
		defer cancel()

		parentDeadline, _ := ctx.Deadline()

		component := runnable.RunnableFunc[int, int](
			func(ctx context.Context, input int) (int, error) {
				deadline, ok := ctx.Deadline()
				if !ok {
					t.Error("expected context deadline")
				}

				if !deadline.Equal(parentDeadline) {
					t.Errorf(
						"want deadline %v, got %v",
						parentDeadline,
						deadline,
					)
				}

				return input, nil
			},
		)

		wrapped := Wrap(
			component,
			WithTimeout[int, int](time.Minute),
		)

		result, err := wrapped.Invoke(ctx, 21)
		if err != nil {
			t.Fatal(err)
		}

		if result != 21 {
			t.Fatalf("want 21, got %d", result)
		}
	})
}

func TestWithTimeoutError(t *testing.T) {
	expectedErr := errors.New("component failed")

	component := runnable.RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			return 0, expectedErr
		},
	)

	wrapped := Wrap(
		component,
		WithTimeout[int, int](time.Second),
	)

	_, err := wrapped.Invoke(context.Background(), 21)

	if !errors.Is(err, expectedErr) {
		t.Fatalf("want %v, got %v", expectedErr, err)
	}
}

func TestWithTimeoutCleanup(t *testing.T) {
	var receivedCtx context.Context

	component := runnable.RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			receivedCtx = ctx
			return input, nil
		},
	)

	wrapped := Wrap(
		component,
		WithTimeout[int, int](time.Minute),
	)

	_, err := wrapped.Invoke(context.Background(), 21)
	if err != nil {
		t.Fatal(err)
	}

	if receivedCtx == nil {
		t.Fatal("component did not receive context")
	}

	if !errors.Is(receivedCtx.Err(), context.Canceled) {
		t.Fatal("child context should be canceled after invocation")
	}
}

func TestWithTimeoutPreservesResult(t *testing.T) {
	component := runnable.RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			<-ctx.Done()

			// 模拟组件忽略取消信号，仍然返回正常结果。
			return input * 2, nil
		},
	)

	wrapped := Wrap(
		component,
		WithTimeout[int, int](10*time.Millisecond),
	)

	result, err := wrapped.Invoke(context.Background(), 21)
	if err != nil {
		t.Fatal(err)
	}

	if result != 42 {
		t.Fatalf("want 42, got %d", result)
	}
}
