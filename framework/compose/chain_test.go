package compose

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"testing"

	"hino/framework/runnable"
)

func TestThen(t *testing.T) {
	first := runnable.RunnableFunc[string, int](
		func(ctx context.Context, input string) (int, error) {
			return strconv.Atoi(input)
		},
	)

	second := runnable.RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			return input * 2, nil
		},
	)

	chain := Then(first, second)

	result, err := chain.Invoke(context.Background(), "21")
	if err != nil {
		t.Fatal(err)
	}

	if result != 42 {
		t.Fatalf("want 42, got %d", result)
	}
}

func TestThenFirstError(t *testing.T) {
	expectedErr := errors.New("first failed")
	secondCalled := false

	first := runnable.RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			return 0, expectedErr
		},
	)

	second := runnable.RunnableFunc[int, string](
		func(ctx context.Context, input int) (string, error) {
			secondCalled = true
			return "OK", nil
		},
	)

	chain := Then(first, second)

	result, err := chain.Invoke(context.Background(), 21)

	if !errors.Is(err, expectedErr) {
		t.Fatalf("want %v, got %v", expectedErr, err)
	}

	if secondCalled {
		t.Fatal("second component should not be called")
	}

	if result != "" {
		t.Fatalf("expected zero value, got %q", result)
	}
}

func TestThenSecondError(t *testing.T) {
	expectedErr := errors.New("second failed")
	firstCalled := false

	first := runnable.RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			firstCalled = true
			return input * 2, nil
		},
	)

	second := runnable.RunnableFunc[int, string](
		func(ctx context.Context, input int) (string, error) {
			if input != 42 {
				t.Errorf("want 42, got %d", input)
			}

			return "", expectedErr
		},
	)

	chain := Then(first, second)

	_, err := chain.Invoke(context.Background(), 21)

	if !errors.Is(err, expectedErr) {
		t.Fatalf("want %v, got %v", expectedErr, err)
	}

	if !firstCalled {
		t.Fatal("first component was not called")
	}
}

func TestThenContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	firstCalled := false
	secondCalled := false

	first := runnable.RunnableFunc[int, int](
		func(received context.Context, input int) (int, error) {
			firstCalled = true

			if received != ctx {
				t.Error("first component received a different context")
			}

			return input * 2, nil
		},
	)

	second := runnable.RunnableFunc[int, int](
		func(received context.Context, input int) (int, error) {
			secondCalled = true

			if received != ctx {
				t.Error("second component received a different context")
			}

			return input + 1, nil
		},
	)

	chain := Then(first, second)

	result, err := chain.Invoke(ctx, 21)
	if err != nil {
		t.Fatal(err)
	}

	if !firstCalled || !secondCalled {
		t.Fatal("not all components were called")
	}

	if result != 43 {
		t.Fatalf("want 43, got %d", result)
	}
}

func TestThenNested(t *testing.T) {
	parse := runnable.RunnableFunc[string, int](
		func(ctx context.Context, input string) (int, error) {
			return strconv.Atoi(input)
		},
	)

	double := runnable.RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			return input * 2, nil
		},
	)

	format := runnable.RunnableFunc[int, string](
		func(ctx context.Context, input int) (string, error) {
			return fmt.Sprintf("Result: %d", input), nil
		},
	)

	var chain runnable.Runnable[string, string] = Then(
		Then(parse, double),
		format,
	)

	result, err := chain.Invoke(context.Background(), "21")
	if err != nil {
		t.Fatal(err)
	}

	if result != "Result: 42" {
		t.Fatalf("want Result: 42, got %q", result)
	}
}

func TestThenReusable(t *testing.T) {
	first := runnable.RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			return input * 2, nil
		},
	)

	second := runnable.RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			return input + 1, nil
		},
	)

	chain := Then(first, second)

	tests := []struct {
		input int
		want  int
	}{
		{input: 1, want: 3},
		{input: 10, want: 21},
		{input: 21, want: 43},
		{input: 0, want: 1},
		{input: -5, want: -9},
	}

	for _, tt := range tests {
		t.Run(strconv.Itoa(tt.input), func(t *testing.T) {
			result, err := chain.Invoke(
				context.Background(),
				tt.input,
			)
			if err != nil {
				t.Fatal(err)
			}

			if result != tt.want {
				t.Fatalf(
					"want %d, got %d",
					tt.want,
					result,
				)
			}
		})
	}
}
