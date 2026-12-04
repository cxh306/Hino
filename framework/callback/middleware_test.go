package callback

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"hino/framework/middleware"
	"hino/framework/runnable"
)

func TestWithCallbackSuccess(t *testing.T) {
	var events []Event

	component := runnable.RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			return input * 2, nil
		},
	)

	wrapped := middleware.Wrap(
		component,
		WithCallback[int, int](
			"double",
			func(ctx context.Context, event Event) {
				events = append(events, event)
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

	if len(events) != 2 {
		t.Fatalf("want 2 events, got %d", len(events))
	}

	if events[0].Type != EventStart {
		t.Fatalf("want start, got %s", events[0].Type)
	}

	if events[1].Type != EventSuccess {
		t.Fatalf("want success, got %s", events[1].Type)
	}

	for _, event := range events {
		if event.Component != "double" {
			t.Fatalf("unexpected component: %s", event.Component)
		}

		if event.Err != nil {
			t.Fatalf("unexpected error: %v", event.Err)
		}

		if event.Timestamp.IsZero() {
			t.Fatal("timestamp should not be zero")
		}
	}
}

func TestWithCallbackError(t *testing.T) {
	expectedErr := errors.New("component failed")

	var events []Event

	component := runnable.RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			return -1, expectedErr
		},
	)

	wrapped := middleware.Wrap(
		component,
		WithCallback[int, int](
			"failed_component",
			func(ctx context.Context, event Event) {
				events = append(events, event)
			},
		),
	)

	result, err := wrapped.Invoke(context.Background(), 21)

	if !errors.Is(err, expectedErr) {
		t.Fatalf("want %v, got %v", expectedErr, err)
	}

	if result != -1 {
		t.Fatalf("want -1, got %d", result)
	}

	if len(events) != 2 {
		t.Fatalf("want 2 events, got %d", len(events))
	}

	if events[0].Type != EventStart {
		t.Fatalf("want start, got %s", events[0].Type)
	}

	if events[0].Err != nil {
		t.Fatal("start event should not contain an error")
	}

	if events[1].Type != EventError {
		t.Fatalf("want error, got %s", events[1].Type)
	}

	if !errors.Is(events[1].Err, expectedErr) {
		t.Fatalf("unexpected event error: %v", events[1].Err)
	}
}

func TestWithCallbackMultiple(t *testing.T) {
	var firstEvents []Event
	var secondEvents []Event

	component := runnable.RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			return input * 2, nil
		},
	)

	wrapped := middleware.Wrap(
		component,
		WithCallback[int, int](
			"double",
			func(ctx context.Context, event Event) {
				firstEvents = append(firstEvents, event)
			},
			func(ctx context.Context, event Event) {
				secondEvents = append(secondEvents, event)
			},
		),
	)

	_, err := wrapped.Invoke(context.Background(), 21)
	if err != nil {
		t.Fatal(err)
	}

	if len(firstEvents) != 2 || len(secondEvents) != 2 {
		t.Fatal("each callback should receive 2 events")
	}

	if !reflect.DeepEqual(firstEvents, secondEvents) {
		t.Fatal("callbacks should receive identical events")
	}
}

func TestWithCallbackOrder(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		expected []string
	}{
		{
			name: "success",
			expected: []string{
				"A.start",
				"B.start",
				"component.invoke",
				"A.success",
				"B.success",
			},
		},
		{
			name: "error",
			err:  errors.New("component failed"),
			expected: []string{
				"A.start",
				"B.start",
				"component.invoke",
				"A.error",
				"B.error",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var records []string

			component := runnable.RunnableFunc[int, int](
				func(ctx context.Context, input int) (int, error) {
					records = append(records, "component.invoke")
					return input, tt.err
				},
			)

			newCallback := func(name string) Callback {
				return func(ctx context.Context, event Event) {
					records = append(
						records,
						name+"."+string(event.Type),
					)
				}
			}

			wrapped := middleware.Wrap(
				component,
				WithCallback[int, int](
					"component",
					newCallback("A"),
					newCallback("B"),
				),
			)

			_, err := wrapped.Invoke(context.Background(), 21)

			if !errors.Is(err, tt.err) {
				t.Fatalf("want %v, got %v", tt.err, err)
			}

			if !reflect.DeepEqual(records, tt.expected) {
				t.Fatalf("want %v, got %v", tt.expected, records)
			}
		})
	}
}

func TestWithCallbackContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	callbackCalls := 0

	component := runnable.RunnableFunc[int, int](
		func(received context.Context, input int) (int, error) {
			if received != ctx {
				t.Error("component received a different context")
			}

			return input * 2, nil
		},
	)

	wrapped := middleware.Wrap(
		component,
		WithCallback[int, int](
			"double",
			func(received context.Context, event Event) {
				callbackCalls++

				if received != ctx {
					t.Error("callback received a different context")
				}
			},
		),
	)

	_, err := wrapped.Invoke(ctx, 21)
	if err != nil {
		t.Fatal(err)
	}

	if callbackCalls != 2 {
		t.Fatalf("want 2 callback calls, got %d", callbackCalls)
	}
}

func TestWithCallbackDuration(t *testing.T) {
	var events []Event
	var componentDuration time.Duration

	component := runnable.RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			start := time.Now()

			time.Sleep(5 * time.Millisecond)

			componentDuration = time.Since(start)

			return input, nil
		},
	)

	wrapped := middleware.Wrap(
		component,
		WithCallback[int, int](
			"component",
			func(ctx context.Context, event Event) {
				events = append(events, event)
			},
		),
	)

	_, err := wrapped.Invoke(context.Background(), 21)
	if err != nil {
		t.Fatal(err)
	}

	if len(events) != 2 {
		t.Fatalf("want 2 events, got %d", len(events))
	}

	if events[0].Duration != 0 {
		t.Fatal("start event duration should be zero")
	}

	if events[1].Duration < componentDuration {
		t.Fatalf(
			"want duration >= %v, got %v",
			componentDuration,
			events[1].Duration,
		)
	}

	if events[1].Timestamp.Before(events[0].Timestamp) {
		t.Fatal("terminal event occurred before start event")
	}
}

func TestWithCallbackEmpty(t *testing.T) {
	component := runnable.RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			return input * 2, nil
		},
	)

	wrapped := middleware.Wrap(
		component,
		WithCallback[int, int]("double"),
	)

	result, err := wrapped.Invoke(context.Background(), 21)
	if err != nil {
		t.Fatal(err)
	}

	if result != 42 {
		t.Fatalf("want 42, got %d", result)
	}
}

func TestWithCallbackNil(t *testing.T) {
	callbackCalls := 0

	component := runnable.RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			return input * 2, nil
		},
	)

	wrapped := middleware.Wrap(
		component,
		WithCallback[int, int](
			"double",
			nil,
			func(ctx context.Context, event Event) {
				callbackCalls++
			},
			nil,
		),
	)

	result, err := wrapped.Invoke(context.Background(), 21)
	if err != nil {
		t.Fatal(err)
	}

	if result != 42 {
		t.Fatalf("want 42, got %d", result)
	}

	if callbackCalls != 2 {
		t.Fatalf("want 2 callback calls, got %d", callbackCalls)
	}
}

func TestWithCallbackReusable(t *testing.T) {
	var events []Event

	component := runnable.RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			return input * 2, nil
		},
	)

	wrapped := middleware.Wrap(
		component,
		WithCallback[int, int](
			"double",
			func(ctx context.Context, event Event) {
				events = append(events, event)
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

	if len(events) != 10 {
		t.Fatalf("want 10 events, got %d", len(events))
	}

	for i := 0; i < len(events); i += 2 {
		if events[i].Type != EventStart {
			t.Fatalf("event %d should be start", i)
		}

		if events[i+1].Type != EventSuccess {
			t.Fatalf("event %d should be success", i+1)
		}
	}
}

func TestWithCallbackClone(t *testing.T) {
	firstCalls := 0
	secondCalls := 0

	component := runnable.RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			return input, nil
		},
	)

	callbacks := []Callback{
		func(ctx context.Context, event Event) {
			firstCalls++
		},
	}

	callbackMiddleware := WithCallback[int, int](
		"component",
		callbacks...,
	)

	callbacks[0] = func(ctx context.Context, event Event) {
		secondCalls++
	}

	wrapped := middleware.Wrap(
		component,
		callbackMiddleware,
	)

	_, err := wrapped.Invoke(context.Background(), 21)
	if err != nil {
		t.Fatal(err)
	}

	if firstCalls != 2 {
		t.Fatalf("want 2 first callback calls, got %d", firstCalls)
	}

	if secondCalls != 0 {
		t.Fatalf("want 0 second callback calls, got %d", secondCalls)
	}
}

func TestWithCallbackCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	var events []Event

	component := runnable.RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			return 0, ctx.Err()
		},
	)

	wrapped := middleware.Wrap(
		component,
		WithCallback[int, int](
			"component",
			func(ctx context.Context, event Event) {
				events = append(events, event)
			},
		),
	)

	_, err := wrapped.Invoke(ctx, 21)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("want context.Canceled, got %v", err)
	}

	if len(events) != 2 {
		t.Fatalf("want 2 events, got %d", len(events))
	}

	if events[0].Type != EventStart {
		t.Fatal("expected start event")
	}

	if events[1].Type != EventError {
		t.Fatal("expected error event")
	}

	if !errors.Is(events[1].Err, context.Canceled) {
		t.Fatalf("unexpected event error: %v", events[1].Err)
	}
}
