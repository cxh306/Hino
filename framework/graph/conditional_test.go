package graph

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sync/atomic"
	"testing"
)

type conditionalExecuteFunc func(
	context.Context,
	*Executor,
) (GraphResult, error)

// 每个测试同时验证串行与并发模式。
func testConditionalExecutionModes(
	t *testing.T,
	test func(*testing.T, conditionalExecuteFunc),
) {
	t.Helper()

	t.Run("sequential", func(t *testing.T) {
		test(t, func(ctx context.Context, e *Executor) (GraphResult, error) {
			return e.Execute(ctx)
		})
	})

	t.Run("concurrent", func(t *testing.T) {
		test(t, func(ctx context.Context, e *Executor) (GraphResult, error) {
			return e.ExecuteConcurrent(
				ctx,
				SchedulerConfig{MaxConcurrent: 3},
			)
		})
	})
}

func boolCondition(expected bool) EdgeCondition {
	return func(ctx context.Context, output any) (bool, error) {
		value, ok := output.(bool)

		if !ok {
			return false, errors.New("expected boolean output")
		}

		return value == expected, nil
	}
}

func TestConditionalPortDiagnosis(t *testing.T) {
	for _, occupied := range []bool{true, false} {
		t.Run(fmt.Sprint(occupied), func(t *testing.T) {
			testConditionalExecutionModes(
				t,
				func(t *testing.T, execute conditionalExecuteFunc) {
					testPortDiagnosis(t, execute, occupied)
				},
			)
		})
	}
}

func testPortDiagnosis(
	t *testing.T,
	execute conditionalExecuteFunc,
	occupied bool,
) {
	t.Helper()

	g := NewGraph()

	var processCalls atomic.Int32
	var otherCalls atomic.Int32

	addExecutorTestNode(
		t, g, "check_port",
		func(ctx context.Context, input NodeInput) (any, error) {
			return occupied, nil
		},
	)

	addExecutorTestNode(
		t, g, "query_process",
		func(ctx context.Context, input NodeInput) (any, error) {
			processCalls.Add(1)

			if input["check_port"] != true {
				return nil, errors.New("invalid port status")
			}

			return "port occupied", nil
		},
	)

	addExecutorTestNode(
		t, g, "check_other_errors",
		func(ctx context.Context, input NodeInput) (any, error) {
			otherCalls.Add(1)

			if input["check_port"] != false {
				return nil, errors.New("invalid port status")
			}

			return "configuration error", nil
		},
	)

	addExecutorTestNode(
		t, g, "diagnosis",
		func(ctx context.Context, input NodeInput) (any, error) {
			if len(input) != 1 {
				return nil, errors.New("expected one active dependency")
			}

			for _, value := range input {
				return value, nil
			}

			return nil, errors.New("missing evidence")
		},
	)

	addTestConditionalEdge(
		t, g,
		"check_port",
		"query_process",
		boolCondition(true),
	)

	addTestConditionalEdge(
		t, g,
		"check_port",
		"check_other_errors",
		boolCondition(false),
	)

	addTestEdges(
		t, g,
		Edge{From: "query_process", To: "diagnosis"},
		Edge{From: "check_other_errors", To: "diagnosis"},
	)

	executor := newTestExecutor(t, g)

	result, err := execute(context.Background(), executor)
	if err != nil {
		t.Fatal(err)
	}

	activeBranch := "query_process"
	skippedBranch := "check_other_errors"
	expectedAnswer := "port occupied"

	if !occupied {
		activeBranch = "check_other_errors"
		skippedBranch = "query_process"
		expectedAnswer = "configuration error"
	}

	assertNodeStatuses(t, result, map[string]NodeStatus{
		"check_port":  NodeSucceeded,
		activeBranch:  NodeSucceeded,
		skippedBranch: NodeSkipped,
		"diagnosis":   NodeSucceeded,
	})

	if result.Outputs["diagnosis"] != expectedAnswer {
		t.Fatalf("unexpected diagnosis: %v", result.Outputs)
	}

	expectedOrder := []string{
		"check_port",
		activeBranch,
		"diagnosis",
	}

	if !reflect.DeepEqual(result.ExecutionOrder, expectedOrder) {
		t.Fatal("unexpected execution order")
	}

	if occupied {
		if processCalls.Load() != 1 || otherCalls.Load() != 0 {
			t.Fatal("unexpected branch execution")
		}
	} else {
		if processCalls.Load() != 0 || otherCalls.Load() != 1 {
			t.Fatal("unexpected branch execution")
		}
	}
}

func TestConditionalSkipPropagation(t *testing.T) {
	testConditionalExecutionModes(
		t,
		func(t *testing.T, execute conditionalExecuteFunc) {
			g := NewGraph()

			addTestNodes(t, g, "A")

			var calls atomic.Int32
			var conditionCalls atomic.Int32

			for _, id := range []string{"B", "C", "D"} {
				addExecutorTestNode(
					t, g, id,
					func(ctx context.Context, input NodeInput) (any, error) {
						calls.Add(1)
						return id, nil
					},
				)
			}

			addTestConditionalEdge(t, g, "A", "B", alwaysInactive)

			addTestConditionalEdge(
				t, g, "B", "C",
				func(ctx context.Context, output any) (bool, error) {
					conditionCalls.Add(1)
					return true, nil
				},
			)

			addTestEdges(t, g, Edge{From: "C", To: "D"})

			executor := newTestExecutor(t, g)

			result, err := execute(context.Background(), executor)
			if err != nil {
				t.Fatal(err)
			}

			assertNodeStatuses(t, result, map[string]NodeStatus{
				"A": NodeSucceeded,
				"B": NodeSkipped,
				"C": NodeSkipped,
				"D": NodeSkipped,
			})

			if calls.Load() != 0 {
				t.Fatal("skipped node was executed")
			}

			if conditionCalls.Load() != 0 {
				t.Fatal("skipped node evaluated condition")
			}
		},
	)
}

//	 A
//	/ \
//
// false   true
//
//	 /     \
//	B       C
//	|       |
//	D       |
//	 \     /
//	    E
func TestConditionalMergeAfterSkipPropagation(t *testing.T) {
	testConditionalExecutionModes(
		t,
		func(t *testing.T, execute conditionalExecuteFunc) {
			g := NewGraph()

			addTestNodes(t, g, "A", "B", "C", "D")

			addExecutorTestNode(
				t, g, "E",
				func(ctx context.Context, input NodeInput) (any, error) {
					expected := NodeInput{"C": "C"}

					if !reflect.DeepEqual(input, expected) {
						return nil, fmt.Errorf("invalid input: %v", input)
					}

					return "merged", nil
				},
			)

			addTestConditionalEdge(t, g, "A", "B", alwaysInactive)
			addTestConditionalEdge(t, g, "A", "C", alwaysActive)

			addTestEdges(
				t, g,
				Edge{From: "B", To: "D"},
				Edge{From: "D", To: "E"},
				Edge{From: "C", To: "E"},
			)

			executor := newTestExecutor(t, g)

			result, err := execute(context.Background(), executor)
			if err != nil {
				t.Fatal(err)
			}

			assertNodeStatuses(t, result, map[string]NodeStatus{
				"A": NodeSucceeded,
				"B": NodeSkipped,
				"C": NodeSucceeded,
				"D": NodeSkipped,
				"E": NodeSucceeded,
			})

			if result.Outputs["E"] != "merged" {
				t.Fatal("unexpected merged output")
			}
		},
	)
}

func TestConditionalAllInactive(t *testing.T) {
	testConditionalExecutionModes(
		t,
		func(t *testing.T, execute conditionalExecuteFunc) {
			g := NewGraph()

			addTestNodes(t, g, "A", "B", "C", "D")

			addTestConditionalEdge(t, g, "A", "B", alwaysInactive)
			addTestConditionalEdge(t, g, "A", "C", alwaysInactive)

			addTestEdges(
				t, g,
				Edge{From: "B", To: "D"},
				Edge{From: "C", To: "D"},
			)

			executor := newTestExecutor(t, g)

			result, err := execute(context.Background(), executor)
			if err != nil {
				t.Fatal(err)
			}

			assertNodeStatuses(t, result, map[string]NodeStatus{
				"A": NodeSucceeded,
				"B": NodeSkipped,
				"C": NodeSkipped,
				"D": NodeSkipped,
			})

			if len(result.Outputs) != 1 {
				t.Fatal("unexpected outputs")
			}
		},
	)
}

func TestConditionalMultipleActive(t *testing.T) {
	testConditionalExecutionModes(
		t,
		func(t *testing.T, execute conditionalExecuteFunc) {
			g := NewGraph()

			addTestNodes(t, g, "A", "B", "C")

			addExecutorTestNode(
				t, g, "D",
				func(ctx context.Context, input NodeInput) (any, error) {
					expected := NodeInput{
						"B": "B",
						"C": "C",
					}

					if !reflect.DeepEqual(input, expected) {
						return nil, fmt.Errorf("invalid input: %v", input)
					}

					return "merged", nil
				},
			)

			addTestConditionalEdge(t, g, "A", "B", alwaysActive)
			addTestConditionalEdge(t, g, "A", "C", alwaysActive)

			addTestEdges(
				t, g,
				Edge{From: "B", To: "D"},
				Edge{From: "C", To: "D"},
			)

			executor := newTestExecutor(t, g)

			result, err := execute(context.Background(), executor)
			if err != nil {
				t.Fatal(err)
			}

			assertNodeStatuses(t, result, map[string]NodeStatus{
				"A": NodeSucceeded,
				"B": NodeSucceeded,
				"C": NodeSucceeded,
				"D": NodeSucceeded,
			})

			if result.Outputs["D"] != "merged" {
				t.Fatal("unexpected merged result")
			}

			assertConcurrentDependencyOrder(t, g, result)
		},
	)
}

func TestConditionalMixedEdges(t *testing.T) {
	testConditionalExecutionModes(
		t,
		func(t *testing.T, execute conditionalExecuteFunc) {
			g := NewGraph()

			addTestNodes(t, g, "A", "B")

			addExecutorTestNode(
				t, g, "C",
				func(ctx context.Context, input NodeInput) (any, error) {
					expected := NodeInput{"B": "B"}

					if !reflect.DeepEqual(input, expected) {
						return nil, fmt.Errorf("invalid input: %v", input)
					}

					return "OK", nil
				},
			)

			addTestConditionalEdge(t, g, "A", "C", alwaysInactive)

			addTestEdges(t, g, Edge{From: "B", To: "C"})

			executor := newTestExecutor(t, g)

			result, err := execute(context.Background(), executor)
			if err != nil {
				t.Fatal(err)
			}

			assertNodeStatuses(t, result, map[string]NodeStatus{
				"A": NodeSucceeded,
				"B": NodeSucceeded,
				"C": NodeSucceeded,
			})
		},
	)
}

func TestConditionalError(t *testing.T) {
	testConditionalExecutionModes(
		t,
		func(t *testing.T, execute conditionalExecuteFunc) {
			g := NewGraph()

			addTestNodes(t, g, "A", "B", "C")

			expectedErr := errors.New("condition failed")

			addTestConditionalEdge(t, g, "A", "B", alwaysActive)

			addTestConditionalEdge(
				t, g, "A", "C",
				func(ctx context.Context, output any) (bool, error) {
					return false, expectedErr
				},
			)

			executor := newTestExecutor(t, g)

			result, err := execute(context.Background(), executor)

			if !errors.Is(err, ErrConditionEvaluation) ||
				!errors.Is(err, expectedErr) {
				t.Fatalf("unexpected error: %v", err)
			}

			assertNodeStatuses(t, result, map[string]NodeStatus{
				"A": NodeSucceeded,
				"B": NodeSkipped,
				"C": NodeSkipped,
			})

			if result.Outputs["A"] != "A" {
				t.Fatal("successful output was lost")
			}
		},
	)
}

func TestConditionalErrorCancelsSibling(t *testing.T) {
	g := NewGraph()

	expectedErr := errors.New("routing failed")

	bStarted := make(chan struct{})
	bExited := make(chan struct{})

	addExecutorTestNode(
		t, g, "A",
		func(ctx context.Context, input NodeInput) (any, error) {
			select {
			case <-bStarted:
				return "A", nil

			case <-ctx.Done():
				return nil, ctx.Err()
			}
		},
	)

	addExecutorTestNode(
		t, g, "B",
		func(ctx context.Context, input NodeInput) (any, error) {
			defer close(bExited)

			close(bStarted)

			<-ctx.Done()

			return nil, ctx.Err()
		},
	)

	addTestNodes(t, g, "C")

	addTestConditionalEdge(
		t, g, "A", "C",
		func(ctx context.Context, output any) (bool, error) {
			return false, expectedErr
		},
	)

	executor := newTestExecutor(t, g)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		schedulerTestTimeout,
	)
	defer cancel()

	result, err := executor.ExecuteConcurrent(
		ctx,
		SchedulerConfig{MaxConcurrent: 2},
	)

	if !errors.Is(err, expectedErr) {
		t.Fatalf("unexpected error: %v", err)
	}

	assertNodeStatuses(t, result, map[string]NodeStatus{
		"A": NodeSucceeded,
		"B": NodeCanceled,
		"C": NodeSkipped,
	})

	select {
	case <-bExited:
	default:
		t.Fatal("scheduler returned before sibling exited")
	}

	if ctx.Err() != nil {
		t.Fatal("parent context was canceled")
	}
}

func TestConditionalContext(t *testing.T) {
	testConditionalExecutionModes(
		t,
		func(t *testing.T, execute conditionalExecuteFunc) {
			g := NewGraph()

			addTestNodes(t, g, "A", "B")

			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			addTestConditionalEdge(
				t, g, "A", "B",
				func(ctx context.Context, output any) (bool, error) {
					cancel()
					return true, nil
				},
			)

			executor := newTestExecutor(t, g)

			result, err := execute(ctx, executor)

			if !errors.Is(err, context.Canceled) {
				t.Fatalf("unexpected error: %v", err)
			}

			assertNodeStatuses(t, result, map[string]NodeStatus{
				"A": NodeSucceeded,
				"B": NodeSkipped,
			})
		},
	)
}

func TestConditionalReusable(t *testing.T) {
	testConditionalExecutionModes(
		t,
		func(t *testing.T, execute conditionalExecuteFunc) {
			g := NewGraph()

			var calls atomic.Int32

			addExecutorTestNode(
				t, g, "A",
				func(ctx context.Context, input NodeInput) (any, error) {
					return calls.Add(1)%2 == 1, nil
				},
			)

			addTestNodes(t, g, "B", "C")

			addTestConditionalEdge(t, g, "A", "B", boolCondition(true))
			addTestConditionalEdge(t, g, "A", "C", boolCondition(false))

			executor := newTestExecutor(t, g)

			first, err := execute(context.Background(), executor)
			if err != nil {
				t.Fatal(err)
			}

			second, err := execute(context.Background(), executor)
			if err != nil {
				t.Fatal(err)
			}

			assertNodeStatuses(t, first, map[string]NodeStatus{
				"A": NodeSucceeded,
				"B": NodeSucceeded,
				"C": NodeSkipped,
			})

			assertNodeStatuses(t, second, map[string]NodeStatus{
				"A": NodeSucceeded,
				"B": NodeSkipped,
				"C": NodeSucceeded,
			})
		},
	)
}

func TestConditionalConcurrentRuns(t *testing.T) {
	g := NewGraph()

	type branchKey struct{}

	addExecutorTestNode(
		t, g, "A",
		func(ctx context.Context, input NodeInput) (any, error) {
			value, ok := ctx.Value(branchKey{}).(bool)

			if !ok {
				return nil, errors.New("missing branch value")
			}

			return value, nil
		},
	)

	addTestNodes(t, g, "B", "C")

	addTestConditionalEdge(t, g, "A", "B", boolCondition(true))
	addTestConditionalEdge(t, g, "A", "C", boolCondition(false))

	executor := newTestExecutor(t, g)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		schedulerTestTimeout,
	)
	defer cancel()

	const runCount = 20

	results := make([]<-chan concurrentTestResult, 0, runCount)

	for i := 0; i < runCount; i++ {
		runCtx := context.WithValue(ctx, branchKey{}, i%2 == 0)

		results = append(
			results,
			startConcurrentExecution(runCtx, executor, 2),
		)
	}

	for i, done := range results {
		outcome := receiveSchedulerTestValue(t, done)

		if outcome.err != nil {
			t.Fatal(outcome.err)
		}

		expected := map[string]NodeStatus{
			"A": NodeSucceeded,
			"B": NodeSucceeded,
			"C": NodeSkipped,
		}

		if i%2 != 0 {
			expected["B"] = NodeSkipped
			expected["C"] = NodeSucceeded
		}

		assertNodeStatuses(t, outcome.result, expected)
	}
}
