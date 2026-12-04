package compose

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"

	"hino/framework/runnable"
)

func paritySelector(
	ctx context.Context,
	input int,
) (string, error) {
	if input%2 == 0 {
		return "even", nil
	}

	return "odd", nil
}

func TestRouter(t *testing.T) {
	even := runnable.RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			return input * 2, nil
		},
	)

	odd := runnable.RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			return input * 3, nil
		},
	)

	component := Router(
		paritySelector,
		map[string]runnable.Runnable[int, int]{
			"even": even,
			"odd":  odd,
		},
	)

	tests := []struct {
		input int
		want  int
	}{
		{input: 2, want: 4},
		{input: 3, want: 9},
		{input: 10, want: 20},
		{input: 21, want: 63},
		{input: 0, want: 0},
		{input: -3, want: -9},
	}

	for _, tt := range tests {
		t.Run(strconv.Itoa(tt.input), func(t *testing.T) {
			result, err := component.Invoke(
				context.Background(),
				tt.input,
			)
			if err != nil {
				t.Fatal(err)
			}

			if result != tt.want {
				t.Fatalf("want %d, got %d", tt.want, result)
			}
		})
	}
}

func TestRouterOnlySelected(t *testing.T) {
	selectorCalls := 0
	evenCalls := 0
	oddCalls := 0

	selector := func(
		ctx context.Context,
		input int,
	) (string, error) {
		selectorCalls++
		return paritySelector(ctx, input)
	}

	even := runnable.RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			evenCalls++
			return input * 2, nil
		},
	)

	odd := runnable.RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			oddCalls++
			return input * 3, nil
		},
	)

	component := Router(
		selector,
		map[string]runnable.Runnable[int, int]{
			"even": even,
			"odd":  odd,
		},
	)

	result, err := component.Invoke(context.Background(), 10)
	if err != nil {
		t.Fatal(err)
	}

	if result != 20 {
		t.Fatalf("want 20, got %d", result)
	}

	if selectorCalls != 1 {
		t.Fatalf("want 1 selector call, got %d", selectorCalls)
	}

	if evenCalls != 1 {
		t.Fatalf("want 1 even call, got %d", evenCalls)
	}

	if oddCalls != 0 {
		t.Fatal("unselected component should not be called")
	}
}

func TestRouterSelectorError(t *testing.T) {
	expectedErr := errors.New("selector failed")
	called := false

	selector := func(
		ctx context.Context,
		input int,
	) (string, error) {
		return "default", expectedErr
	}

	target := runnable.RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			called = true
			return input, nil
		},
	)

	component := Router(
		selector,
		map[string]runnable.Runnable[int, int]{
			"default": target,
		},
	)

	result, err := component.Invoke(context.Background(), 21)

	if !errors.Is(err, expectedErr) {
		t.Fatalf("want %v, got %v", expectedErr, err)
	}

	if result != 0 {
		t.Fatalf("want zero value, got %d", result)
	}

	if called {
		t.Fatal("component should not be called")
	}
}

func TestRouterNotFound(t *testing.T) {
	selector := func(
		ctx context.Context,
		input int,
	) (string, error) {
		return "unknown", nil
	}

	component := Router(
		selector,
		map[string]runnable.Runnable[int, int]{},
	)

	result, err := component.Invoke(context.Background(), 21)

	if !errors.Is(err, ErrRouteNotFound) {
		t.Fatalf("want ErrRouteNotFound, got %v", err)
	}

	if !strings.Contains(err.Error(), "unknown") {
		t.Fatalf("route name missing from error: %v", err)
	}

	if result != 0 {
		t.Fatalf("want zero value, got %d", result)
	}
}

func TestRouterNilSelector(t *testing.T) {
	called := false

	target := runnable.RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			called = true
			return input, nil
		},
	)

	component := Router[int, int](
		nil,
		map[string]runnable.Runnable[int, int]{
			"default": target,
		},
	)

	result, err := component.Invoke(context.Background(), 21)

	if !errors.Is(err, ErrNilSelector) {
		t.Fatalf("want ErrNilSelector, got %v", err)
	}

	if result != 0 {
		t.Fatalf("want zero value, got %d", result)
	}

	if called {
		t.Fatal("component should not be called")
	}
}

func TestRouterNilRoute(t *testing.T) {
	selector := func(
		ctx context.Context,
		input int,
	) (string, error) {
		return "default", nil
	}

	component := Router(
		selector,
		map[string]runnable.Runnable[int, int]{
			"default": nil,
		},
	)

	result, err := component.Invoke(context.Background(), 21)

	if !errors.Is(err, ErrNilRoute) {
		t.Fatalf("want ErrNilRoute, got %v", err)
	}

	if !strings.Contains(err.Error(), "default") {
		t.Fatalf("route name missing from error: %v", err)
	}

	if result != 0 {
		t.Fatalf("want zero value, got %d", result)
	}
}

func TestRouterComponentError(t *testing.T) {
	expectedErr := errors.New("component failed")

	selector := func(
		ctx context.Context,
		input int,
	) (string, error) {
		return "default", nil
	}

	target := runnable.RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			return -1, expectedErr
		},
	)

	component := Router(
		selector,
		map[string]runnable.Runnable[int, int]{
			"default": target,
		},
	)

	result, err := component.Invoke(context.Background(), 21)

	if !errors.Is(err, expectedErr) {
		t.Fatalf("want %v, got %v", expectedErr, err)
	}

	if result != -1 {
		t.Fatalf("want -1, got %d", result)
	}
}

func TestRouterContext(t *testing.T) {
	t.Run("context propagation", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		selector := func(
			received context.Context,
			input int,
		) (string, error) {
			if received != ctx {
				t.Error("selector received a different context")
			}

			if input != 21 {
				t.Errorf("unexpected selector input: %d", input)
			}

			return "default", nil
		}

		target := runnable.RunnableFunc[int, int](
			func(received context.Context, input int) (int, error) {
				if received != ctx {
					t.Error("component received a different context")
				}

				if input != 21 {
					t.Errorf("unexpected component input: %d", input)
				}

				return input * 2, nil
			},
		)

		component := Router(
			selector,
			map[string]runnable.Runnable[int, int]{
				"default": target,
			},
		)

		result, err := component.Invoke(ctx, 21)
		if err != nil {
			t.Fatal(err)
		}

		if result != 42 {
			t.Fatalf("want 42, got %d", result)
		}
	})

	t.Run("already canceled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		selectorCalled := false
		componentCalled := false

		selector := func(
			ctx context.Context,
			input int,
		) (string, error) {
			selectorCalled = true
			return "default", nil
		}

		target := runnable.RunnableFunc[int, int](
			func(ctx context.Context, input int) (int, error) {
				componentCalled = true
				return input, nil
			},
		)

		component := Router(
			selector,
			map[string]runnable.Runnable[int, int]{
				"default": target,
			},
		)

		_, err := component.Invoke(ctx, 21)

		if !errors.Is(err, context.Canceled) {
			t.Fatalf("want context.Canceled, got %v", err)
		}

		if selectorCalled || componentCalled {
			t.Fatal("selector and component should not be called")
		}
	})

	t.Run("canceled during selection", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		componentCalled := false

		selector := func(
			ctx context.Context,
			input int,
		) (string, error) {
			cancel()
			return "default", nil
		}

		target := runnable.RunnableFunc[int, int](
			func(ctx context.Context, input int) (int, error) {
				componentCalled = true
				return input, nil
			},
		)

		component := Router(
			selector,
			map[string]runnable.Runnable[int, int]{
				"default": target,
			},
		)

		_, err := component.Invoke(ctx, 21)

		if !errors.Is(err, context.Canceled) {
			t.Fatalf("want context.Canceled, got %v", err)
		}

		if componentCalled {
			t.Fatal("component should not be called")
		}
	})
}

func TestRouterClone(t *testing.T) {
	selector := func(
		ctx context.Context,
		input int,
	) (string, error) {
		return "default", nil
	}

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

	routes := map[string]runnable.Runnable[int, int]{
		"default": first,
	}

	component := Router(selector, routes)

	routes["default"] = second

	result, err := component.Invoke(context.Background(), 21)
	if err != nil {
		t.Fatal(err)
	}

	if result != 42 {
		t.Fatalf("want 42, got %d", result)
	}

	delete(routes, "default")

	result, err = component.Invoke(context.Background(), 21)
	if err != nil {
		t.Fatal(err)
	}

	if result != 42 {
		t.Fatalf("want 42, got %d", result)
	}
}

func TestRouterReusable(t *testing.T) {
	evenCalls := 0
	oddCalls := 0

	even := runnable.RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			evenCalls++
			return input * 2, nil
		},
	)

	odd := runnable.RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			oddCalls++
			return input * 3, nil
		},
	)

	component := Router(
		paritySelector,
		map[string]runnable.Runnable[int, int]{
			"even": even,
			"odd":  odd,
		},
	)

	tests := []struct {
		input int
		want  int
	}{
		{input: 2, want: 4},
		{input: 3, want: 9},
		{input: 4, want: 8},
		{input: 5, want: 15},
	}

	for _, tt := range tests {
		result, err := component.Invoke(
			context.Background(),
			tt.input,
		)
		if err != nil {
			t.Fatal(err)
		}

		if result != tt.want {
			t.Fatalf("want %d, got %d", tt.want, result)
		}
	}

	if evenCalls != 2 {
		t.Fatalf("want 2 even calls, got %d", evenCalls)
	}

	if oddCalls != 2 {
		t.Fatalf("want 2 odd calls, got %d", oddCalls)
	}
}

func TestRouterComposition(t *testing.T) {
	parse := runnable.RunnableFunc[string, int](
		func(ctx context.Context, input string) (int, error) {
			return strconv.Atoi(input)
		},
	)

	even := runnable.RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			return input * 2, nil
		},
	)

	odd := runnable.RunnableFunc[int, int](
		func(ctx context.Context, input int) (int, error) {
			return input * 3, nil
		},
	)

	router := Router(
		paritySelector,
		map[string]runnable.Runnable[int, int]{
			"even": even,
			"odd":  odd,
		},
	)

	format := runnable.RunnableFunc[int, string](
		func(ctx context.Context, input int) (string, error) {
			return strconv.Itoa(input), nil
		},
	)

	var component runnable.Runnable[string, string] = Then(
		Then(parse, router),
		format,
	)

	tests := []struct {
		input string
		want  string
	}{
		{input: "10", want: "20"},
		{input: "21", want: "63"},
	}

	for _, tt := range tests {
		result, err := component.Invoke(
			context.Background(),
			tt.input,
		)
		if err != nil {
			t.Fatal(err)
		}

		if result != tt.want {
			t.Fatalf("want %q, got %q", tt.want, result)
		}
	}
}
