package compose

import (
	"context"
	"errors"
	"testing"
)

func TestGraphBranchRouting(t *testing.T) {
	ctx := context.Background()
	g := NewGraph[int, int]()

	graphMust(t, g.AddLambdaNode(
		"router",
		InvokableLambda(
			func(ctx context.Context, input int) (int, error) {
				return input, nil
			},
		),
	))

	graphMust(t, g.AddLambdaNode(
		"positive",
		InvokableLambda(
			func(ctx context.Context, input int) (int, error) {
				return input * 2, nil
			},
		),
	))

	graphMust(t, g.AddLambdaNode(
		"negative",
		InvokableLambda(
			func(ctx context.Context, input int) (int, error) {
				return -input, nil
			},
		),
	))

	branch := NewGraphBranch(
		func(ctx context.Context, input int) (string, error) {
			if input >= 0 {
				return "positive", nil
			}

			return "negative", nil
		},
		map[string]bool{
			"positive": true,
			"negative": true,
		},
	)

	graphMust(t, g.AddEdge(START, "router"))
	graphMust(t, g.AddBranch("router", branch))
	graphMust(t, g.AddEdge("positive", END))
	graphMust(t, g.AddEdge("negative", END))

	r, err := g.Compile(ctx)
	graphMust(t, err)

	cases := []struct {
		input int
		want  int
	}{
		{5, 10},
		{-5, 5},
		{0, 0},
	}

	for _, tc := range cases {
		result, err := r.Invoke(ctx, tc.input)
		graphMust(t, err)

		if result != tc.want {
			t.Fatalf(
				"input %d: expected %d, got %d",
				tc.input, tc.want, result,
			)
		}
	}
}

func newCounterGraph(
	t *testing.T,
	target int,
) *Graph[int, int] {
	t.Helper()

	g := NewGraph[int, int]()

	graphMust(t, g.AddLambdaNode(
		"counter",
		InvokableLambda(
			func(ctx context.Context, input int) (int, error) {
				return input + 1, nil
			},
		),
	))

	graphMust(t, g.AddEdge(START, "counter"))

	graphMust(t, g.AddBranch(
		"counter",
		NewGraphBranch(
			func(ctx context.Context, input int) (string, error) {
				if input >= target {
					return END, nil
				}

				return "counter", nil
			},
			map[string]bool{
				"counter": true,
				END:       true,
			},
		),
	))

	return g
}

func TestGraphBranchLoop(t *testing.T) {
	ctx := context.Background()

	g := newCounterGraph(t, 3)

	r, err := g.Compile(
		ctx,
		WithMaxRunSteps(3),
	)
	graphMust(t, err)

	result, err := r.Invoke(ctx, 0)
	graphMust(t, err)

	if result != 3 {
		t.Fatalf("expected 3, got %d", result)
	}

	// 再次运行时，步数必须重新计数。
	result, err = r.Invoke(ctx, 0)
	graphMust(t, err)

	if result != 3 {
		t.Fatal("unexpected second result")
	}
}

func TestGraphBranchMaxRunSteps(t *testing.T) {
	ctx := context.Background()

	g := newCounterGraph(t, 100)

	r, err := g.Compile(
		ctx,
		WithMaxRunSteps(3),
	)
	graphMust(t, err)

	_, err = r.Invoke(ctx, 0)

	if !errors.Is(err, ErrMaxRunSteps) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestGraphInvalidMaxRunSteps(t *testing.T) {
	g := newCounterGraph(t, 3)

	for _, steps := range []int{0, -1} {
		_, err := g.Compile(
			context.Background(),
			WithMaxRunSteps(steps),
		)

		if err == nil {
			t.Fatalf("expected error for %d steps", steps)
		}
	}
}

func TestGraphBranchUnexpectedTarget(t *testing.T) {
	ctx := context.Background()

	branch := NewGraphBranch(
		func(ctx context.Context, input string) (string, error) {
			return "unknown", nil
		},
		map[string]bool{
			END: true,
		},
	)

	if _, err := branch.resolve(ctx, "hello"); err == nil {
		t.Fatal("expected unexpected target error")
	}
}

func TestGraphBranchErrorPropagation(t *testing.T) {
	expected := errors.New("condition failed")

	branch := NewGraphBranch(
		func(ctx context.Context, input string) (string, error) {
			return "", expected
		},
		map[string]bool{
			END: true,
		},
	)

	g := NewGraph[string, string]()

	graphMust(t, g.AddLambdaNode(
		"A", graphIdentityLambda(),
	))

	graphMust(t, g.AddEdge(START, "A"))
	graphMust(t, g.AddBranch("A", branch))

	r, err := g.Compile(context.Background())
	graphMust(t, err)

	_, err = r.Invoke(context.Background(), "hello")

	if !errors.Is(err, expected) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestGraphBranchTargetSnapshot(t *testing.T) {
	endNodes := map[string]bool{
		END: true,
	}

	branch := NewGraphBranch(
		func(ctx context.Context, input string) (string, error) {
			return END, nil
		},
		endNodes,
	)

	delete(endNodes, END)

	next, err := branch.resolve(
		context.Background(),
		"hello",
	)
	graphMust(t, err)

	if next != END {
		t.Fatal("branch target was unexpectedly changed")
	}
}

func TestGraphBranchInputTypeMismatch(t *testing.T) {
	g := NewGraph[string, string]()

	graphMust(t, g.AddLambdaNode(
		"A", graphIdentityLambda(),
	))

	graphMust(t, g.AddEdge(START, "A"))

	graphMust(t, g.AddBranch(
		"A",
		NewGraphBranch(
			func(ctx context.Context, input int) (string, error) {
				return END, nil
			},
			map[string]bool{
				END: true,
			},
		),
	))

	if _, err := g.Compile(context.Background()); err == nil {
		t.Fatal("expected branch input type mismatch")
	}
}

func TestGraphBranchTargetTypeMismatch(t *testing.T) {
	g := NewGraph[string, string]()

	graphMust(t, g.AddLambdaNode(
		"A", graphIdentityLambda(),
	))

	graphMust(t, g.AddLambdaNode(
		"B",
		InvokableLambda(
			func(ctx context.Context, input int) (string, error) {
				return "result", nil
			},
		),
	))

	graphMust(t, g.AddEdge(START, "A"))

	graphMust(t, g.AddBranch(
		"A",
		NewGraphBranch(
			func(ctx context.Context, input string) (string, error) {
				return END, nil
			},
			map[string]bool{
				"B": true,
				END: true,
			},
		),
	))

	graphMust(t, g.AddEdge("B", END))

	if _, err := g.Compile(context.Background()); err == nil {
		t.Fatal("expected branch target type mismatch")
	}
}

func TestGraphBranchClosedCycle(t *testing.T) {
	g := NewGraph[string, string]()

	for _, key := range []string{"A", "B", "C"} {
		graphMust(t, g.AddLambdaNode(
			key, graphIdentityLambda(),
		))
	}

	graphMust(t, g.AddEdge(START, "A"))

	graphMust(t, g.AddBranch(
		"A",
		NewGraphBranch(
			func(ctx context.Context, input string) (string, error) {
				return END, nil
			},
			map[string]bool{
				END: true,
				"B": true,
			},
		),
	))

	graphMust(t, g.AddEdge("B", "C"))
	graphMust(t, g.AddEdge("C", "B"))

	if _, err := g.Compile(context.Background()); err == nil {
		t.Fatal("expected closed cycle error")
	}
}

func TestGraphBranchRegistrationConflict(t *testing.T) {
	branch := NewGraphBranch(
		func(ctx context.Context, input string) (string, error) {
			return END, nil
		},
		map[string]bool{
			END: true,
		},
	)

	t.Run("edge first", func(t *testing.T) {
		g := NewGraph[string, string]()

		graphMust(t, g.AddEdge(START, END))

		if err := g.AddBranch(START, branch); err == nil {
			t.Fatal("expected edge conflict")
		}
	})

	t.Run("branch first", func(t *testing.T) {
		g := NewGraph[string, string]()

		graphMust(t, g.AddBranch(START, branch))

		if err := g.AddEdge(START, END); err == nil {
			t.Fatal("expected branch conflict")
		}
	})
}
