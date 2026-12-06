package graph

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
)

func testFailureExecutionModes(
	t *testing.T,
	policy FailurePolicy,
	test func(*testing.T, conditionalExecuteFunc),
) {
	t.Helper()

	t.Run("sequential", func(t *testing.T) {
		test(t, func(
			ctx context.Context,
			executor *Executor,
		) (GraphResult, error) {
			return executor.ExecuteWithPolicy(ctx, policy)
		})
	})

	t.Run("concurrent", func(t *testing.T) {
		test(t, func(
			ctx context.Context,
			executor *Executor,
		) (GraphResult, error) {
			return executor.ExecuteConcurrent(
				ctx,
				SchedulerConfig{
					MaxConcurrent: 3,
					FailurePolicy: policy,
				},
			)
		})
	})
}

func addFailedTestNode(
	t *testing.T,
	g *Graph,
	id string,
	nodeErr error,
) {
	t.Helper()

	addExecutorTestNode(
		t, g, id,
		func(ctx context.Context, input NodeInput) (any, error) {
			return nil, nodeErr
		},
	)
}

func addTestWeakEdge(
	t *testing.T,
	g *Graph,
	from, to string,
) {
	t.Helper()

	if err := g.AddWeakEdge(from, to); err != nil {
		t.Fatal(err)
	}
}

func TestInvalidFailurePolicy(t *testing.T) {
	executor := newTestExecutor(
		t,
		newTestGraph(t),
	)

	testFailureExecutionModes(
		t,
		FailurePolicy(100),
		func(t *testing.T, execute conditionalExecuteFunc) {
			_, err := execute(
				context.Background(),
				executor,
			)

			if !errors.Is(err, ErrInvalidFailurePolicy) {
				t.Fatalf("unexpected error: %v", err)
			}
		},
	)
}

func TestAddWeakEdge(t *testing.T) {
	g := NewGraph()

	addTestNodes(t, g, "A", "B", "C")

	addTestWeakEdge(t, g, "A", "B")

	addTestEdges(
		t, g,
		Edge{From: "B", To: "C"},
	)

	weakEdge := Edge{From: "A", To: "B"}
	strongEdge := Edge{From: "B", To: "C"}

	if g.dependencyTypes[weakEdge] != DependencyWeak {
		t.Fatal("expected weak dependency")
	}

	if g.dependencyTypes[strongEdge] != DependencyStrong {
		t.Fatal("ordinary edge should be strong")
	}

	compiled := compileRoutingTestGraph(t, g)

	if compiled.dependencyTypes[weakEdge] != DependencyWeak {
		t.Fatal("weak dependency was not compiled")
	}

	if compiled.InDegrees()["B"] != 1 {
		t.Fatal("weak edge must participate in topology")
	}

	// 验证编译后的依赖类型与 Graph Builder 隔离。
	g.dependencyTypes[weakEdge] = DependencyStrong

	if compiled.dependencyTypes[weakEdge] != DependencyWeak {
		t.Fatal("compiled dependency was modified")
	}
}

func TestAddWeakEdgeInvalid(t *testing.T) {
	g := NewGraph()

	addTestNodes(t, g, "A", "B", "C")

	addTestEdges(
		t, g,
		Edge{From: "A", To: "B"},
	)

	addTestConditionalEdge(
		t, g, "A", "C", alwaysActive,
	)

	tests := []struct {
		from string
		to   string
		err  error
	}{
		{"A", "B", ErrDuplicateEdge},
		{"A", "C", ErrDuplicateEdge},
		{"A", "A", ErrSelfLoop},
		{"A", "missing", ErrNodeNotFound},
	}

	for _, tt := range tests {
		err := g.AddWeakEdge(tt.from, tt.to)

		if !errors.Is(err, tt.err) {
			t.Fatalf(
				"%s -> %s: unexpected error %v",
				tt.from,
				tt.to,
				err,
			)
		}
	}

	if len(g.dependencyTypes) != 0 {
		t.Fatal("invalid weak edge modified the graph")
	}

	addTestWeakEdge(t, g, "B", "C")

	if err := g.AddEdge("B", "C"); !errors.Is(
		err,
		ErrDuplicateEdge,
	) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestWeakEdgeCycle(t *testing.T) {
	g := NewGraph()

	addTestNodes(t, g, "A", "B")

	addTestEdges(t, g, Edge{From: "A", To: "B"})

	addTestWeakEdge(t, g, "B", "A")

	_, err := g.Compile()

	if !errors.Is(err, ErrCycleDetected) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestFailureDefaultPolicy(t *testing.T) {
	testConditionalExecutionModes(
		t,
		func(t *testing.T, execute conditionalExecuteFunc) {
			g := NewGraph()

			expectedErr := errors.New("read config failed")

			addFailedTestNode(t, g, "A", expectedErr)
			addTestNodes(t, g, "B")

			// 即使 B 是弱依赖，默认 Fail-Fast 仍然停止 Graph。
			addTestWeakEdge(t, g, "A", "B")

			executor := newTestExecutor(t, g)

			result, err := execute(
				context.Background(),
				executor,
			)

			if !errors.Is(err, expectedErr) {
				t.Fatalf("unexpected error: %v", err)
			}

			assertNodeStatuses(t, result, map[string]NodeStatus{
				"A": NodeFailed,
				"B": NodeSkipped,
			})
		},
	)
}

// A ----> C
// B ----> C
//
// B 执行失败。
// B -> C 为强依赖时，C 必须跳过。
func TestStrongDependencyFailure(t *testing.T) {
	testFailureExecutionModes(
		t,
		FailureContinue,
		func(t *testing.T, execute conditionalExecuteFunc) {
			g := NewGraph()

			expectedErr := errors.New("node B failed")

			addTestNodes(t, g, "A")
			addFailedTestNode(t, g, "B", expectedErr)

			var cCalls atomic.Int32

			addExecutorTestNode(
				t, g, "C",
				func(ctx context.Context, input NodeInput) (any, error) {
					cCalls.Add(1)
					return "C", nil
				},
			)

			addTestEdges(
				t, g,
				Edge{From: "A", To: "C"},
				Edge{From: "B", To: "C"},
			)

			executor := newTestExecutor(t, g)

			result, err := execute(
				context.Background(),
				executor,
			)

			if !errors.Is(err, expectedErr) {
				t.Fatalf("unexpected error: %v", err)
			}

			assertNodeStatuses(t, result, map[string]NodeStatus{
				"A": NodeSucceeded,
				"B": NodeFailed,
				"C": NodeSkipped,
			})

			if !errors.Is(
				result.NodeStates["C"].Err,
				ErrDependencyFailed,
			) {
				t.Fatal("missing dependency failure error")
			}

			if cCalls.Load() != 0 {
				t.Fatal("blocked node was executed")
			}
		},
	)
}

// A --强--> C
// B --弱--> C
//
// B 执行失败，但 C 仍然可以根据 A 的输出执行。
func TestWeakDependencyFailure(t *testing.T) {
	testFailureExecutionModes(
		t,
		FailureContinue,
		func(t *testing.T, execute conditionalExecuteFunc) {
			g := NewGraph()

			expectedErr := errors.New("node B failed")

			addTestNodes(t, g, "A")
			addFailedTestNode(t, g, "B", expectedErr)

			addExecutorTestNode(
				t, g, "C",
				func(ctx context.Context, input NodeInput) (any, error) {
					expected := NodeInput{
						"A": "A",
					}

					if !reflect.DeepEqual(input, expected) {
						return nil, fmt.Errorf(
							"unexpected input: %v",
							input,
						)
					}

					return "degraded result", nil
				},
			)

			addTestEdges(
				t, g,
				Edge{From: "A", To: "C"},
			)

			addTestWeakEdge(t, g, "B", "C")

			executor := newTestExecutor(t, g)

			result, err := execute(
				context.Background(),
				executor,
			)

			if !errors.Is(err, expectedErr) {
				t.Fatalf("unexpected error: %v", err)
			}

			assertNodeStatuses(t, result, map[string]NodeStatus{
				"A": NodeSucceeded,
				"B": NodeFailed,
				"C": NodeSucceeded,
			})

			if result.Outputs["C"] != "degraded result" {
				t.Fatal("missing degraded result")
			}
		},
	)
}

// A ---> B ---> C
//
//	↑
//	D
//
// A 失败后，B 和 C 都必须跳过。
func TestStrongFailurePropagation(t *testing.T) {
	testFailureExecutionModes(
		t,
		FailureContinue,
		func(t *testing.T, execute conditionalExecuteFunc) {
			g := NewGraph()

			expectedErr := errors.New("node A failed")

			addFailedTestNode(t, g, "A", expectedErr)
			addTestNodes(t, g, "B", "C", "D")

			addTestEdges(
				t, g,
				Edge{From: "A", To: "B"},
				Edge{From: "B", To: "C"},
				Edge{From: "D", To: "C"},
			)

			executor := newTestExecutor(t, g)

			result, err := execute(
				context.Background(),
				executor,
			)

			if !errors.Is(err, expectedErr) {
				t.Fatalf("unexpected error: %v", err)
			}

			assertNodeStatuses(t, result, map[string]NodeStatus{
				"A": NodeFailed,
				"B": NodeSkipped,
				"C": NodeSkipped,
				"D": NodeSucceeded,
			})

			for _, id := range []string{"B", "C"} {
				if !errors.Is(
					result.NodeStates[id].Err,
					ErrDependencyFailed,
				) {
					t.Fatalf("missing dependency error: %s", id)
				}
			}
		},
	)
}

// A --强--> B --弱--> C
//
//	↑
//	D
//
// A 失败，B 被阻断，但 C 仍可继续执行。
func TestWeakFailurePropagation(t *testing.T) {
	testFailureExecutionModes(
		t,
		FailureContinue,
		func(t *testing.T, execute conditionalExecuteFunc) {
			g := NewGraph()

			expectedErr := errors.New("node A failed")

			addFailedTestNode(t, g, "A", expectedErr)
			addTestNodes(t, g, "B", "D")

			addExecutorTestNode(
				t, g, "C",
				func(ctx context.Context, input NodeInput) (any, error) {
					expected := NodeInput{"D": "D"}

					if !reflect.DeepEqual(input, expected) {
						return nil, fmt.Errorf(
							"unexpected input: %v",
							input,
						)
					}

					return "OK", nil
				},
			)

			addTestEdges(
				t, g,
				Edge{From: "A", To: "B"},
				Edge{From: "D", To: "C"},
			)

			addTestWeakEdge(t, g, "B", "C")

			executor := newTestExecutor(t, g)

			result, err := execute(
				context.Background(),
				executor,
			)

			if !errors.Is(err, expectedErr) {
				t.Fatalf("unexpected error: %v", err)
			}

			assertNodeStatuses(t, result, map[string]NodeStatus{
				"A": NodeFailed,
				"B": NodeSkipped,
				"C": NodeSucceeded,
				"D": NodeSucceeded,
			})

			if result.Outputs["C"] != "OK" {
				t.Fatal("missing degraded result")
			}
		},
	)
}

func TestAllWeakDependenciesFailed(t *testing.T) {
	testFailureExecutionModes(
		t,
		FailureContinue,
		func(t *testing.T, execute conditionalExecuteFunc) {
			g := NewGraph()

			errA := errors.New("node A failed")
			errB := errors.New("node B failed")

			addFailedTestNode(t, g, "A", errA)
			addFailedTestNode(t, g, "B", errB)

			addExecutorTestNode(
				t, g, "C",
				func(ctx context.Context, input NodeInput) (any, error) {
					if len(input) != 0 {
						return nil, errors.New(
							"expected empty input",
						)
					}

					return "fallback", nil
				},
			)

			addTestWeakEdge(t, g, "A", "C")
			addTestWeakEdge(t, g, "B", "C")

			executor := newTestExecutor(t, g)

			result, err := execute(
				context.Background(),
				executor,
			)

			if !errors.Is(err, errA) || !errors.Is(err, errB) {
				t.Fatalf("missing node errors: %v", err)
			}

			assertNodeStatuses(t, result, map[string]NodeStatus{
				"A": NodeFailed,
				"B": NodeFailed,
				"C": NodeSucceeded,
			})

			if result.Outputs["C"] != "fallback" {
				t.Fatal("missing fallback result")
			}
		},
	)
}

func TestContinueIndependentNodes(t *testing.T) {
	testFailureExecutionModes(
		t,
		FailureContinue,
		func(t *testing.T, execute conditionalExecuteFunc) {
			g := NewGraph()

			expectedErr := errors.New("node A failed")

			addFailedTestNode(t, g, "A", expectedErr)
			addTestNodes(t, g, "B", "C")

			addTestEdges(
				t, g,
				Edge{From: "B", To: "C"},
			)

			executor := newTestExecutor(t, g)

			result, err := execute(
				context.Background(),
				executor,
			)

			if !errors.Is(err, expectedErr) {
				t.Fatalf("unexpected error: %v", err)
			}

			assertNodeStatuses(t, result, map[string]NodeStatus{
				"A": NodeFailed,
				"B": NodeSucceeded,
				"C": NodeSucceeded,
			})
		},
	)
}

func TestContinueMultipleErrors(t *testing.T) {
	testFailureExecutionModes(
		t,
		FailureContinue,
		func(t *testing.T, execute conditionalExecuteFunc) {
			g := NewGraph()

			errA := errors.New("error from A")
			errB := errors.New("error from B")

			addFailedTestNode(t, g, "A", errA)
			addFailedTestNode(t, g, "B", errB)
			addTestNodes(t, g, "C")

			executor := newTestExecutor(t, g)

			result, err := execute(
				context.Background(),
				executor,
			)

			if !errors.Is(err, errA) ||
				!errors.Is(err, errB) {
				t.Fatalf("missing aggregated errors: %v", err)
			}

			// 错误顺序按照拓扑顺序，而非 Goroutine 完成顺序。
			indexA := strings.Index(err.Error(), errA.Error())
			indexB := strings.Index(err.Error(), errB.Error())

			if indexA >= indexB {
				t.Fatal("errors are not in topological order")
			}

			assertNodeStatuses(t, result, map[string]NodeStatus{
				"A": NodeFailed,
				"B": NodeFailed,
				"C": NodeSucceeded,
			})
		},
	)
}

// 正常条件分支跳过不能被误认为强依赖失败。
func TestContinueConditionalSkip(t *testing.T) {
	testFailureExecutionModes(
		t,
		FailureContinue,
		func(t *testing.T, execute conditionalExecuteFunc) {
			g := NewGraph()

			addTestNodes(t, g, "A", "B", "C")

			addExecutorTestNode(
				t, g, "D",
				func(ctx context.Context, input NodeInput) (any, error) {
					expected := NodeInput{"C": "C"}

					if !reflect.DeepEqual(input, expected) {
						return nil, fmt.Errorf(
							"unexpected input: %v",
							input,
						)
					}

					return "OK", nil
				},
			)

			addTestConditionalEdge(
				t, g, "A", "B", alwaysInactive,
			)

			addTestEdges(
				t, g,
				Edge{From: "B", To: "D"},
				Edge{From: "C", To: "D"},
			)

			executor := newTestExecutor(t, g)

			result, err := execute(
				context.Background(),
				executor,
			)
			if err != nil {
				t.Fatal(err)
			}

			assertNodeStatuses(t, result, map[string]NodeStatus{
				"A": NodeSucceeded,
				"B": NodeSkipped,
				"C": NodeSucceeded,
				"D": NodeSucceeded,
			})

			if result.NodeStates["B"].Err != nil {
				t.Fatal("normal skip should not have an error")
			}
		},
	)
}

func TestFailedConditionalDependency(t *testing.T) {
	testFailureExecutionModes(
		t,
		FailureContinue,
		func(t *testing.T, execute conditionalExecuteFunc) {
			g := NewGraph()

			expectedErr := errors.New("node A failed")

			addFailedTestNode(t, g, "A", expectedErr)
			addTestNodes(t, g, "B")

			var conditionCalls atomic.Int32

			addTestConditionalEdge(
				t, g, "A", "B",
				func(ctx context.Context, output any) (bool, error) {
					conditionCalls.Add(1)
					return true, nil
				},
			)

			executor := newTestExecutor(t, g)

			result, err := execute(
				context.Background(),
				executor,
			)

			if !errors.Is(err, expectedErr) {
				t.Fatalf("unexpected error: %v", err)
			}

			assertNodeStatuses(t, result, map[string]NodeStatus{
				"A": NodeFailed,
				"B": NodeSkipped,
			})

			if conditionCalls.Load() != 0 {
				t.Fatal("failed node evaluated condition")
			}

			if !errors.Is(
				result.NodeStates["B"].Err,
				ErrDependencyFailed,
			) {
				t.Fatal("conditional dependency should be blocked")
			}
		},
	)
}

// A 失败后 B 降级执行。
// B 执行期间取消父 Context。
// 已发生的 A 错误不能丢失。
func TestContinueContextCanceled(t *testing.T) {
	testFailureExecutionModes(
		t,
		FailureContinue,
		func(t *testing.T, execute conditionalExecuteFunc) {
			g := NewGraph()

			expectedErr := errors.New("node A failed")

			ctx, cancel := context.WithCancel(
				context.Background(),
			)
			defer cancel()

			addFailedTestNode(t, g, "A", expectedErr)

			addExecutorTestNode(
				t, g, "B",
				func(ctx context.Context, input NodeInput) (any, error) {
					cancel()
					return "discarded", nil
				},
			)

			addTestNodes(t, g, "C")

			addTestWeakEdge(t, g, "A", "B")

			addTestEdges(
				t, g,
				Edge{From: "B", To: "C"},
			)

			executor := newTestExecutor(t, g)

			result, err := execute(ctx, executor)

			if !errors.Is(err, context.Canceled) {
				t.Fatal("missing context cancellation")
			}

			if !errors.Is(err, expectedErr) {
				t.Fatal("previous node error was lost")
			}

			assertNodeStatuses(t, result, map[string]NodeStatus{
				"A": NodeFailed,
				"B": NodeCanceled,
				"C": NodeSkipped,
			})
		},
	)
}

func TestContinueConditionError(t *testing.T) {
	testFailureExecutionModes(
		t,
		FailureContinue,
		func(t *testing.T, execute conditionalExecuteFunc) {
			g := NewGraph()

			addTestNodes(t, g, "A", "B")

			expectedErr := errors.New("condition failed")

			addTestConditionalEdge(
				t, g, "A", "B",
				func(ctx context.Context, output any) (bool, error) {
					return false, expectedErr
				},
			)

			executor := newTestExecutor(t, g)

			result, err := execute(
				context.Background(),
				executor,
			)

			if !errors.Is(err, expectedErr) ||
				!errors.Is(err, ErrConditionEvaluation) {
				t.Fatalf("unexpected error: %v", err)
			}

			assertNodeStatuses(t, result, map[string]NodeStatus{
				"A": NodeSucceeded,
				"B": NodeSkipped,
			})
		},
	)
}

func TestNodePanicRecovery(t *testing.T) {
	for _, policy := range []FailurePolicy{
		FailureFailFast,
		FailureContinue,
	} {
		t.Run(fmt.Sprint(policy), func(t *testing.T) {
			testFailureExecutionModes(
				t,
				policy,
				func(t *testing.T, execute conditionalExecuteFunc) {
					g := NewGraph()

					addExecutorTestNode(
						t, g, "A",
						func(ctx context.Context, input NodeInput) (any, error) {
							panic("unexpected panic")
						},
					)

					addTestNodes(t, g, "B")

					addTestWeakEdge(t, g, "A", "B")

					executor := newTestExecutor(t, g)

					ctx, cancel := context.WithTimeout(
						context.Background(),
						schedulerTestTimeout,
					)
					defer cancel()

					result, err := execute(ctx, executor)

					if !errors.Is(err, ErrNodePanic) {
						t.Fatalf("unexpected error: %v", err)
					}

					if !errors.Is(
						result.NodeStates["A"].Err,
						ErrNodePanic,
					) {
						t.Fatal("node panic error was lost")
					}

					if !strings.Contains(
						err.Error(),
						"unexpected panic",
					) {
						t.Fatal("panic detail was lost")
					}

					expectedB := NodeSkipped

					if policy == FailureContinue {
						expectedB = NodeSucceeded
					}

					assertNodeStatuses(t, result, map[string]NodeStatus{
						"A": NodeFailed,
						"B": expectedB,
					})
				},
			)
		})
	}
}

func TestConditionPanicRecovery(t *testing.T) {
	for _, policy := range []FailurePolicy{
		FailureFailFast,
		FailureContinue,
	} {
		t.Run(fmt.Sprint(policy), func(t *testing.T) {
			testFailureExecutionModes(
				t,
				policy,
				func(t *testing.T, execute conditionalExecuteFunc) {
					g := NewGraph()

					addTestNodes(t, g, "A", "B", "C")

					addTestConditionalEdge(
						t, g, "A", "B", alwaysActive,
					)

					addTestConditionalEdge(
						t, g, "A", "C",
						func(ctx context.Context, output any) (bool, error) {
							panic("condition panic")
						},
					)

					executor := newTestExecutor(t, g)

					result, err := execute(
						context.Background(),
						executor,
					)

					if !errors.Is(err, ErrConditionPanic) {
						t.Fatalf("unexpected error: %v", err)
					}

					if !errors.Is(err, ErrConditionEvaluation) {
						t.Fatal("missing condition evaluation error")
					}

					assertNodeStatuses(t, result, map[string]NodeStatus{
						"A": NodeSucceeded,
						"B": NodeSkipped,
						"C": NodeSkipped,
					})
				},
			)
		})
	}
}

// 节点 Panic 后，Scheduler 必须取消兄弟节点，
// 并在所有已经启动的 Worker 退出后返回。
func TestNodePanicCancelsSibling(t *testing.T) {
	g := NewGraph()

	bStarted := make(chan struct{})
	bExited := make(chan struct{})

	addExecutorTestNode(
		t, g, "A",
		func(ctx context.Context, input NodeInput) (any, error) {
			select {
			case <-bStarted:
				panic("node A panic")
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

	executor := newTestExecutor(t, g)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		schedulerTestTimeout,
	)
	defer cancel()

	done := startConcurrentExecution(
		ctx,
		executor,
		2,
	)

	outcome := receiveSchedulerTestValue(t, done)

	if !errors.Is(outcome.err, ErrNodePanic) {
		t.Fatalf("unexpected error: %v", outcome.err)
	}

	assertNodeStatuses(t, outcome.result, map[string]NodeStatus{
		"A": NodeFailed,
		"B": NodeCanceled,
		"C": NodeSkipped,
	})

	select {
	case <-bExited:
	default:
		t.Fatal("scheduler returned before worker exited")
	}

	if ctx.Err() != nil {
		t.Fatal("parent context should not be canceled")
	}
}

func TestFailureStateIsolation(t *testing.T) {
	testFailureExecutionModes(
		t,
		FailureContinue,
		func(t *testing.T, execute conditionalExecuteFunc) {
			g := NewGraph()

			expectedErr := errors.New("first run failed")

			var calls atomic.Int32

			addExecutorTestNode(
				t, g, "A",
				func(ctx context.Context, input NodeInput) (any, error) {
					if calls.Add(1) == 1 {
						return nil, expectedErr
					}

					return "A", nil
				},
			)

			addTestNodes(t, g, "B")

			addTestEdges(
				t, g,
				Edge{From: "A", To: "B"},
			)

			executor := newTestExecutor(t, g)

			first, err := execute(
				context.Background(),
				executor,
			)

			if !errors.Is(err, expectedErr) {
				t.Fatalf("unexpected error: %v", err)
			}

			second, err := execute(
				context.Background(),
				executor,
			)
			if err != nil {
				t.Fatal(err)
			}

			assertNodeStatuses(t, first, map[string]NodeStatus{
				"A": NodeFailed,
				"B": NodeSkipped,
			})

			assertNodeStatuses(t, second, map[string]NodeStatus{
				"A": NodeSucceeded,
				"B": NodeSucceeded,
			})
		},
	)
}
