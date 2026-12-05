package graph

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"hino/framework/middleware"
	"hino/framework/runnable"
)

func addExecutorTestNode(
	t *testing.T,
	g *Graph,
	id string,
	handler func(context.Context, NodeInput) (any, error),
) {
	t.Helper()

	node, err := NewNode(
		id,
		runnable.RunnableFunc[NodeInput, any](handler),
	)
	if err != nil {
		t.Fatal(err)
	}

	if err := g.AddNode(node); err != nil {
		t.Fatal(err)
	}
}

func newTestExecutor(
	t *testing.T,
	g *Graph,
) *Executor {
	t.Helper()

	compiled, err := g.Compile()
	if err != nil {
		t.Fatal(err)
	}

	executor, err := NewExecutor(compiled)
	if err != nil {
		t.Fatal(err)
	}

	return executor
}

func TestNewExecutor(t *testing.T) {
	g := newTestGraph(t)

	compiled, err := g.Compile()
	if err != nil {
		t.Fatal(err)
	}

	executor, err := NewExecutor(compiled)
	if err != nil {
		t.Fatal(err)
	}

	if executor == nil {
		t.Fatal("expected executor")
	}

	if executor.graph != compiled {
		t.Fatal("unexpected compiled graph")
	}
}

func TestNewExecutorInvalidGraph(t *testing.T) {
	tests := []struct {
		name  string
		graph *CompiledGraph
	}{
		{
			name:  "nil graph",
			graph: nil,
		},
		{
			name:  "empty compiled graph",
			graph: &CompiledGraph{},
		},
		{
			name: "missing topological order",
			graph: &CompiledGraph{
				nodes: map[string]Node{
					"A": newTestNode("A"),
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			executor, err := NewExecutor(tt.graph)

			if !errors.Is(err, ErrInvalidCompiledGraph) {
				t.Fatalf(
					"want ErrInvalidCompiledGraph, got %v",
					err,
				)
			}

			if executor != nil {
				t.Fatal("expected nil executor")
			}
		})
	}
}

func TestExecutorSingleNode(t *testing.T) {
	g := NewGraph()

	addExecutorTestNode(
		t,
		g,
		"A",
		func(
			ctx context.Context,
			input NodeInput,
		) (any, error) {
			if input == nil {
				t.Error("expected non-nil input")
			}

			if len(input) != 0 {
				t.Error("root node should have no dependencies")
			}

			return "OK", nil
		},
	)

	executor := newTestExecutor(t, g)

	result, err := executor.Execute(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	expected := GraphResult{
		Outputs: map[string]any{
			"A": "OK",
		},
		ExecutionOrder: []string{"A"},
	}

	if !sameGraphResultData(result, expected) {
		t.Fatalf("want %+v, got %+v", expected, result)
	}
}

func TestExecutorOrder(t *testing.T) {
	g := NewGraph()

	var actualOrder []string

	for _, id := range []string{"D", "C", "B", "A"} {
		addExecutorTestNode(
			t,
			g,
			id,
			func(
				ctx context.Context,
				input NodeInput,
			) (any, error) {
				actualOrder = append(actualOrder, id)

				return id, nil
			},
		)
	}

	addTestEdges(
		t,
		g,
		Edge{From: "A", To: "C"},
		Edge{From: "B", To: "D"},
		Edge{From: "C", To: "D"},
	)

	executor := newTestExecutor(t, g)

	result, err := executor.Execute(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	expected := []string{"A", "B", "C", "D"}

	if !reflect.DeepEqual(actualOrder, expected) {
		t.Fatalf(
			"want execution order %v, got %v",
			expected,
			actualOrder,
		)
	}

	if !reflect.DeepEqual(
		result.ExecutionOrder,
		expected,
	) {
		t.Fatal("incorrect recorded execution order")
	}

	if len(result.Outputs) != 4 {
		t.Fatal("expected four outputs")
	}
}

func TestExecutorDependencyInput(t *testing.T) {
	g := NewGraph()

	addExecutorTestNode(
		t,
		g,
		"A",
		func(
			ctx context.Context,
			input NodeInput,
		) (any, error) {
			return 8080, nil
		},
	)

	addExecutorTestNode(
		t,
		g,
		"B",
		func(
			ctx context.Context,
			input NodeInput,
		) (any, error) {
			expected := NodeInput{
				"A": 8080,
			}

			if !reflect.DeepEqual(input, expected) {
				t.Fatalf("unexpected input: %+v", input)
			}

			return true, nil
		},
	)

	addExecutorTestNode(
		t,
		g,
		"C",
		func(
			ctx context.Context,
			input NodeInput,
		) (any, error) {
			expected := NodeInput{
				"B": true,
			}

			if !reflect.DeepEqual(input, expected) {
				t.Fatalf("unexpected input: %+v", input)
			}

			// A 不是 C 的直接依赖。
			if _, exists := input["A"]; exists {
				t.Fatal("unexpected transitive dependency")
			}

			return "port occupied", nil
		},
	)

	addTestEdges(
		t,
		g,
		Edge{From: "A", To: "B"},
		Edge{From: "B", To: "C"},
	)

	executor := newTestExecutor(t, g)

	result, err := executor.Execute(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	expected := map[string]any{
		"A": 8080,
		"B": true,
		"C": "port occupied",
	}

	if !reflect.DeepEqual(result.Outputs, expected) {
		t.Fatalf(
			"want %+v, got %+v",
			expected,
			result.Outputs,
		)
	}
}

func TestExecutorDiamondGraph(t *testing.T) {
	g := NewGraph()

	//     A = 10
	//    /      \
	// B = 20   C = 30
	//    \      /
	//     D = 50

	addExecutorTestNode(
		t,
		g,
		"A",
		func(
			ctx context.Context,
			input NodeInput,
		) (any, error) {
			return 10, nil
		},
	)

	addExecutorTestNode(
		t,
		g,
		"B",
		func(
			ctx context.Context,
			input NodeInput,
		) (any, error) {
			value, ok := input["A"].(int)
			if !ok {
				return nil, errors.New("invalid A output")
			}

			return value * 2, nil
		},
	)

	addExecutorTestNode(
		t,
		g,
		"C",
		func(
			ctx context.Context,
			input NodeInput,
		) (any, error) {
			value, ok := input["A"].(int)
			if !ok {
				return nil, errors.New("invalid A output")
			}

			return value * 3, nil
		},
	)

	addExecutorTestNode(
		t,
		g,
		"D",
		func(
			ctx context.Context,
			input NodeInput,
		) (any, error) {
			if len(input) != 2 {
				t.Fatalf("unexpected input: %+v", input)
			}

			if _, exists := input["A"]; exists {
				t.Fatal("A is not a direct dependency")
			}

			b, ok := input["B"].(int)
			if !ok {
				return nil, errors.New("invalid B output")
			}

			c, ok := input["C"].(int)
			if !ok {
				return nil, errors.New("invalid C output")
			}

			return b + c, nil
		},
	)

	addTestEdges(
		t,
		g,
		Edge{From: "A", To: "B"},
		Edge{From: "A", To: "C"},
		Edge{From: "B", To: "D"},
		Edge{From: "C", To: "D"},
	)

	executor := newTestExecutor(t, g)

	result, err := executor.Execute(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	expected := GraphResult{
		Outputs: map[string]any{
			"A": 10,
			"B": 20,
			"C": 30,
			"D": 50,
		},
		ExecutionOrder: []string{
			"A", "B", "C", "D",
		},
	}

	if !sameGraphResultData(result, expected) {
		t.Fatalf(
			"want %+v, got %+v",
			expected,
			result,
		)
	}
}

func TestExecutorError(t *testing.T) {
	g := NewGraph()

	expectedErr := errors.New("node execution failed")

	addTestNodes(t, g, "A")

	addExecutorTestNode(
		t,
		g,
		"B",
		func(
			ctx context.Context,
			input NodeInput,
		) (any, error) {
			return "partial output", expectedErr
		},
	)

	addExecutorTestNode(
		t,
		g,
		"C",
		func(
			ctx context.Context,
			input NodeInput,
		) (any, error) {
			t.Error("node C should not execute")

			return nil, nil
		},
	)

	addTestEdges(
		t,
		g,
		Edge{From: "A", To: "B"},
		Edge{From: "B", To: "C"},
	)

	executor := newTestExecutor(t, g)

	result, err := executor.Execute(context.Background())

	if !errors.Is(err, expectedErr) {
		t.Fatalf("want %v, got %v", expectedErr, err)
	}

	if !strings.Contains(err.Error(), `"B"`) {
		t.Fatal("error should contain failed node ID")
	}

	expected := GraphResult{
		Outputs: map[string]any{
			"A": "A",
		},
		ExecutionOrder: []string{"A"},
	}

	if !sameGraphResultData(result, expected) {
		t.Fatalf(
			"want partial result %+v, got %+v",
			expected,
			result,
		)
	}
}

func TestExecutorFailFast(t *testing.T) {
	g := NewGraph()

	expectedErr := errors.New("A failed")

	addExecutorTestNode(
		t,
		g,
		"A",
		func(
			ctx context.Context,
			input NodeInput,
		) (any, error) {
			return nil, expectedErr
		},
	)

	// B 是独立节点，不依赖 A。
	addExecutorTestNode(
		t,
		g,
		"B",
		func(
			ctx context.Context,
			input NodeInput,
		) (any, error) {
			t.Error("independent node should not execute after failure")

			return nil, nil
		},
	)

	executor := newTestExecutor(t, g)

	result, err := executor.Execute(context.Background())

	if !errors.Is(err, expectedErr) {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(result.Outputs) != 0 {
		t.Fatal("expected empty outputs")
	}

	if len(result.ExecutionOrder) != 0 {
		t.Fatal("expected empty execution order")
	}
}

func TestExecutorContext(t *testing.T) {
	t.Run("context propagation", func(t *testing.T) {
		g := NewGraph()

		type requestKey struct{}

		parent := context.WithValue(
			context.Background(),
			requestKey{},
			"request-001",
		)

		ctx, cancel := context.WithCancel(parent)
		defer cancel()

		addExecutorTestNode(
			t,
			g,
			"A",
			func(
				received context.Context,
				input NodeInput,
			) (any, error) {
				if received.Value(requestKey{}) != "request-001" {
					return nil, errors.New("context value lost")
				}

				id, exists := NodeIDFromContext(received)

				if !exists || id != "A" {
					return nil, errors.New("invalid node ID")
				}

				return "OK", nil
			},
		)

		executor := newTestExecutor(t, g)

		result, err := executor.Execute(ctx)
		if err != nil {
			t.Fatal(err)
		}

		if result.Outputs["A"] != "OK" {
			t.Fatal("unexpected output")
		}
	})

	t.Run("already canceled", func(t *testing.T) {
		g := NewGraph()

		addExecutorTestNode(
			t,
			g,
			"A",
			func(
				ctx context.Context,
				input NodeInput,
			) (any, error) {
				t.Error("canceled graph should not execute")

				return nil, nil
			},
		)

		executor := newTestExecutor(t, g)

		ctx, cancel := context.WithCancel(
			context.Background(),
		)

		cancel()

		result, err := executor.Execute(ctx)

		if !errors.Is(err, context.Canceled) {
			t.Fatalf("unexpected error: %v", err)
		}

		if len(result.Outputs) != 0 {
			t.Fatal("expected empty outputs")
		}
	})

	t.Run("canceled during execution", func(t *testing.T) {
		g := NewGraph()

		ctx, cancel := context.WithCancel(
			context.Background(),
		)
		defer cancel()

		addTestNodes(t, g, "A")

		addExecutorTestNode(
			t,
			g,
			"B",
			func(
				ctx context.Context,
				input NodeInput,
			) (any, error) {
				cancel()

				return nil, ctx.Err()
			},
		)

		addExecutorTestNode(
			t,
			g,
			"C",
			func(
				ctx context.Context,
				input NodeInput,
			) (any, error) {
				t.Error("node C should not execute")

				return nil, nil
			},
		)

		addTestEdges(
			t,
			g,
			Edge{From: "A", To: "B"},
			Edge{From: "B", To: "C"},
		)

		executor := newTestExecutor(t, g)

		result, err := executor.Execute(ctx)

		if !errors.Is(err, context.Canceled) {
			t.Fatalf("unexpected error: %v", err)
		}

		expected := GraphResult{
			Outputs: map[string]any{
				"A": "A",
			},
			ExecutionOrder: []string{"A"},
		}

		if !sameGraphResultData(result, expected) {
			t.Fatalf("unexpected result: %+v", result)
		}
	})

	t.Run("node ignores cancellation", func(t *testing.T) {
		g := NewGraph()

		ctx, cancel := context.WithCancel(
			context.Background(),
		)
		defer cancel()

		addExecutorTestNode(
			t,
			g,
			"A",
			func(
				ctx context.Context,
				input NodeInput,
			) (any, error) {
				cancel()

				// 模拟节点忽略 Context 取消。
				return "OK", nil
			},
		)

		executor := newTestExecutor(t, g)

		result, err := executor.Execute(ctx)

		if !errors.Is(err, context.Canceled) {
			t.Fatalf("unexpected error: %v", err)
		}

		if len(result.Outputs) != 0 {
			t.Fatal("canceled node output should not be committed")
		}

		if len(result.ExecutionOrder) != 0 {
			t.Fatal("canceled node should not be recorded as successful")
		}
	})
}

func TestExecutorReusable(t *testing.T) {
	g := NewGraph()

	calls := 0

	addExecutorTestNode(
		t,
		g,
		"A",
		func(
			ctx context.Context,
			input NodeInput,
		) (any, error) {
			calls++

			return calls, nil
		},
	)

	addExecutorTestNode(
		t,
		g,
		"B",
		func(
			ctx context.Context,
			input NodeInput,
		) (any, error) {
			return input["A"].(int) * 10, nil
		},
	)

	addTestEdges(
		t,
		g,
		Edge{From: "A", To: "B"},
	)

	executor := newTestExecutor(t, g)

	first, err := executor.Execute(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	// 修改第一次执行结果。
	first.Outputs["A"] = 100
	first.Outputs["external"] = "modified"
	first.ExecutionOrder[0] = "modified"

	second, err := executor.Execute(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	expected := GraphResult{
		Outputs: map[string]any{
			"A": 2,
			"B": 20,
		},
		ExecutionOrder: []string{"A", "B"},
	}

	if !sameGraphResultData(second, expected) {
		t.Fatalf("unexpected second result: %+v", second)
	}

	if first.Outputs["B"] != 10 {
		t.Fatal("second execution modified first result")
	}

	if calls != 2 {
		t.Fatalf("want 2 calls, got %d", calls)
	}
}

func TestExecutorInputIsolation(t *testing.T) {
	g := NewGraph()

	addExecutorTestNode(
		t,
		g,
		"A",
		func(
			ctx context.Context,
			input NodeInput,
		) (any, error) {
			return 10, nil
		},
	)

	addExecutorTestNode(
		t,
		g,
		"B",
		func(
			ctx context.Context,
			input NodeInput,
		) (any, error) {
			// 修改当前节点的输入 Map。
			input["A"] = 100
			input["extra"] = "modified"

			delete(input, "A")

			return "B", nil
		},
	)

	addExecutorTestNode(
		t,
		g,
		"C",
		func(
			ctx context.Context,
			input NodeInput,
		) (any, error) {
			expected := NodeInput{
				"A": 10,
			}

			if !reflect.DeepEqual(input, expected) {
				t.Fatalf("unexpected input: %+v", input)
			}

			return input["A"], nil
		},
	)

	addTestEdges(
		t,
		g,
		Edge{From: "A", To: "B"},
		Edge{From: "A", To: "C"},
	)

	executor := newTestExecutor(t, g)

	result, err := executor.Execute(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	if result.Outputs["A"] != 10 {
		t.Fatal("node modified upstream result map")
	}

	if result.Outputs["C"] != 10 {
		t.Fatal("node input was polluted")
	}

	if _, exists := result.Outputs["extra"]; exists {
		t.Fatal("unexpected output")
	}
}

func TestExecutorNilOutput(t *testing.T) {
	g := NewGraph()

	addExecutorTestNode(
		t,
		g,
		"A",
		func(
			ctx context.Context,
			input NodeInput,
		) (any, error) {
			return nil, nil
		},
	)

	addExecutorTestNode(
		t,
		g,
		"B",
		func(
			ctx context.Context,
			input NodeInput,
		) (any, error) {
			output, exists := input["A"]

			if !exists {
				t.Fatal("dependency should exist")
			}

			if output != nil {
				t.Fatal("expected nil dependency output")
			}

			return "OK", nil
		},
	)

	addTestEdges(
		t,
		g,
		Edge{From: "A", To: "B"},
	)

	executor := newTestExecutor(t, g)

	result, err := executor.Execute(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	output, exists := result.Outputs["A"]

	if !exists || output != nil {
		t.Fatal("nil output should be preserved")
	}

	if result.Outputs["B"] != "OK" {
		t.Fatal("unexpected downstream output")
	}
}

func TestBuildNodeInput(t *testing.T) {
	outputs := map[string]any{
		"A": 10,
		"B": 20,
		"C": 30,
	}

	input, err := buildNodeInput(
		[]string{"A", "C"},
		outputs,
	)
	if err != nil {
		t.Fatal(err)
	}

	expected := NodeInput{
		"A": 10,
		"C": 30,
	}

	if !reflect.DeepEqual(input, expected) {
		t.Fatalf("want %+v, got %+v", expected, input)
	}

	input["A"] = 100

	if outputs["A"] != 10 {
		t.Fatal("original outputs were modified")
	}
}

func TestBuildNodeInputMissingDependency(t *testing.T) {
	outputs := map[string]any{
		"A": 10,
	}

	input, err := buildNodeInput(
		[]string{"A", "B"},
		outputs,
	)

	if !errors.Is(err, ErrDependencyNotReady) {
		t.Fatalf(
			"want ErrDependencyNotReady, got %v",
			err,
		)
	}

	if !strings.Contains(err.Error(), `"B"`) {
		t.Fatal("error should contain missing dependency ID")
	}

	if input != nil {
		t.Fatal("expected nil input")
	}
}

func TestBuildNodeInputRoot(t *testing.T) {
	input, err := buildNodeInput(nil, nil)
	if err != nil {
		t.Fatal(err)
	}

	if input == nil {
		t.Fatal("expected non-nil input")
	}

	if len(input) != 0 {
		t.Fatal("root node should have empty input")
	}
}

func TestExecutorMiddleware(t *testing.T) {
	g := NewGraph()

	calls := 0

	transientErr := errors.New("temporary failure")

	component := runnable.RunnableFunc[NodeInput, any](
		func(
			ctx context.Context,
			input NodeInput,
		) (any, error) {
			calls++

			if calls == 1 {
				return nil, transientErr
			}

			return 8080, nil
		},
	)

	wrapped := middleware.Wrap(
		component,
		middleware.WithRetry[NodeInput, any](
			middleware.RetryConfig{
				MaxAttempts: 2,
				ShouldRetry: func(err error) bool {
					return errors.Is(err, transientErr)
				},
			},
		),
	)

	if err := g.AddNode(Node{
		ID:        "A",
		Component: wrapped,
	}); err != nil {
		t.Fatal(err)
	}

	executor := newTestExecutor(t, g)

	result, err := executor.Execute(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	if calls != 2 {
		t.Fatalf("want 2 component calls, got %d", calls)
	}

	if result.Outputs["A"] != 8080 {
		t.Fatal("unexpected output")
	}

	// Middleware 重试两次，但逻辑节点只成功执行一次。
	expected := []string{"A"}

	if !reflect.DeepEqual(
		result.ExecutionOrder,
		expected,
	) {
		t.Fatal("unexpected execution order")
	}
}

func TestExecutorTimeoutMiddleware(t *testing.T) {
	g := NewGraph()

	component := runnable.RunnableFunc[NodeInput, any](
		func(
			ctx context.Context,
			input NodeInput,
		) (any, error) {
			<-ctx.Done()

			return nil, ctx.Err()
		},
	)

	wrapped := middleware.Wrap(
		component,
		middleware.WithTimeout[NodeInput, any](
			20*time.Millisecond,
		),
	)

	if err := g.AddNode(Node{
		ID:        "A",
		Component: wrapped,
	}); err != nil {
		t.Fatal(err)
	}

	executor := newTestExecutor(t, g)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		3*time.Second,
	)
	defer cancel()

	result, err := executor.Execute(ctx)

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf(
			"want context.DeadlineExceeded, got %v",
			err,
		)
	}

	if len(result.Outputs) != 0 {
		t.Fatal("timed-out node should not have successful output")
	}

	if ctx.Err() != nil {
		t.Fatal("parent context should remain valid")
	}

	assertNodeStatuses(
		t,
		result,
		map[string]NodeStatus{
			"A": NodeFailed,
		},
	)

	if !errors.Is(
		result.NodeStates["A"].Err,
		context.DeadlineExceeded,
	) {
		t.Fatal("missing node timeout error")
	}
}

// 使用模拟业务数据验证服务故障诊断的数据流转。
func TestExecutorServiceDiagnosis(t *testing.T) {
	g := NewGraph()

	addExecutorTestNode(
		t,
		g,
		"read_config",
		func(
			ctx context.Context,
			input NodeInput,
		) (any, error) {
			return 8080, nil
		},
	)

	addExecutorTestNode(
		t,
		g,
		"read_log",
		func(
			ctx context.Context,
			input NodeInput,
		) (any, error) {
			return "bind address already in use", nil
		},
	)

	type PortStatus struct {
		Port     int
		Occupied bool
	}

	addExecutorTestNode(
		t,
		g,
		"check_port",
		func(
			ctx context.Context,
			input NodeInput,
		) (any, error) {
			port, ok := input["read_config"].(int)
			if !ok {
				return nil, errors.New("invalid port")
			}

			return PortStatus{
				Port:     port,
				Occupied: true,
			}, nil
		},
	)

	addExecutorTestNode(
		t,
		g,
		"diagnosis",
		func(
			ctx context.Context,
			input NodeInput,
		) (any, error) {
			log, ok := input["read_log"].(string)
			if !ok {
				return nil, errors.New("invalid log")
			}

			status, ok := input["check_port"].(PortStatus)
			if !ok {
				return nil, errors.New("invalid port status")
			}

			if status.Port == 8080 &&
				status.Occupied &&
				strings.Contains(log, "address already in use") {
				return "port conflict", nil
			}

			return "unknown cause", nil
		},
	)

	addTestEdges(
		t,
		g,
		Edge{
			From: "read_config",
			To:   "check_port",
		},
		Edge{
			From: "read_log",
			To:   "diagnosis",
		},
		Edge{
			From: "check_port",
			To:   "diagnosis",
		},
	)

	executor := newTestExecutor(t, g)

	result, err := executor.Execute(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	if result.Outputs["diagnosis"] != "port conflict" {
		t.Fatalf("unexpected diagnosis: %+v", result.Outputs)
	}

	expectedOrder := []string{
		"read_config",
		"read_log",
		"check_port",
		"diagnosis",
	}

	if !reflect.DeepEqual(
		result.ExecutionOrder,
		expectedOrder,
	) {
		t.Fatalf(
			"unexpected execution order: %v",
			result.ExecutionOrder,
		)
	}
}

func TestExecutorNodeStates(t *testing.T) {
	g := newTestGraph(t)

	executor := newTestExecutor(t, g)

	result, err := executor.Execute(
		context.Background(),
	)
	if err != nil {
		t.Fatal(err)
	}

	assertNodeStatuses(
		t,
		result,
		map[string]NodeStatus{
			"A": NodeSucceeded,
			"B": NodeSucceeded,
			"C": NodeSucceeded,
			"D": NodeSucceeded,
		},
	)
}

func TestExecutorFailureStates(t *testing.T) {
	g := NewGraph()

	expectedErr := errors.New("query failed")

	addTestNodes(t, g, "A", "C")

	addExecutorTestNode(
		t,
		g,
		"B",
		func(
			ctx context.Context,
			input NodeInput,
		) (any, error) {
			return nil, expectedErr
		},
	)

	addTestEdges(
		t,
		g,
		Edge{From: "A", To: "B"},
		Edge{From: "B", To: "C"},
	)

	executor := newTestExecutor(t, g)

	result, err := executor.Execute(
		context.Background(),
	)

	if !errors.Is(err, expectedErr) {
		t.Fatalf("unexpected error: %v", err)
	}

	assertNodeStatuses(
		t,
		result,
		map[string]NodeStatus{
			"A": NodeSucceeded,
			"B": NodeFailed,
			"C": NodeSkipped,
		},
	)

	if !errors.Is(
		result.NodeStates["B"].Err,
		expectedErr,
	) {
		t.Fatal("node error was not preserved")
	}
}

func TestExecutorCanceledStates(t *testing.T) {
	g := NewGraph()

	ctx, cancel := context.WithCancel(
		context.Background(),
	)
	defer cancel()

	addTestNodes(t, g, "A", "C")

	addExecutorTestNode(
		t,
		g,
		"B",
		func(
			ctx context.Context,
			input NodeInput,
		) (any, error) {
			cancel()

			return "discarded output", nil
		},
	)

	addTestEdges(
		t,
		g,
		Edge{From: "A", To: "B"},
		Edge{From: "B", To: "C"},
	)

	executor := newTestExecutor(t, g)

	result, err := executor.Execute(ctx)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("unexpected error: %v", err)
	}

	assertNodeStatuses(
		t,
		result,
		map[string]NodeStatus{
			"A": NodeSucceeded,
			"B": NodeCanceled,
			"C": NodeSkipped,
		},
	)

	if !errors.Is(
		result.NodeStates["B"].Err,
		context.Canceled,
	) {
		t.Fatal("missing cancellation error")
	}
}

func TestExecutorNodeContext(t *testing.T) {
	g := NewGraph()

	var captured context.Context

	addExecutorTestNode(
		t,
		g,
		"A",
		func(
			ctx context.Context,
			input NodeInput,
		) (any, error) {
			captured = ctx

			id, exists := NodeIDFromContext(ctx)

			if !exists || id != "A" {
				return nil, errors.New("invalid node context")
			}

			return "OK", nil
		},
	)

	executor := newTestExecutor(t, g)

	parent := context.Background()

	result, err := executor.Execute(parent)
	if err != nil {
		t.Fatal(err)
	}

	if result.Outputs["A"] != "OK" {
		t.Fatal("unexpected output")
	}

	if !errors.Is(
		captured.Err(),
		context.Canceled,
	) {
		t.Fatal("node context was not released")
	}

	if parent.Err() != nil {
		t.Fatal("parent context was canceled")
	}
}
