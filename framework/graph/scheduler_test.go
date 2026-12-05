package graph

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const schedulerTestTimeout = 3 * time.Second

type concurrentTestResult struct {
	result GraphResult
	err    error
}

func startConcurrentExecution(
	ctx context.Context,
	executor *Executor,
	maxConcurrent int,
) <-chan concurrentTestResult {
	done := make(chan concurrentTestResult, 1)

	go func() {
		result, err := executor.ExecuteConcurrent(
			ctx,
			SchedulerConfig{
				MaxConcurrent: maxConcurrent,
			},
		)

		done <- concurrentTestResult{
			result: result,
			err:    err,
		}
	}()

	return done
}

func receiveSchedulerTestValue[T any](
	t *testing.T,
	ch <-chan T,
) T {
	t.Helper()

	timer := time.NewTimer(schedulerTestTimeout)
	defer timer.Stop()

	select {
	case value := <-ch:
		return value

	case <-timer.C:
		t.Fatal("scheduler test timed out")

		var zero T
		return zero
	}
}

func assertConcurrentDependencyOrder(
	t *testing.T,
	g *Graph,
	result GraphResult,
) {
	t.Helper()

	if len(result.ExecutionOrder) != len(g.Nodes()) {
		t.Fatal("incorrect execution order length")
	}

	positions := make(
		map[string]int,
		len(result.ExecutionOrder),
	)

	for index, id := range result.ExecutionOrder {
		if _, exists := positions[id]; exists {
			t.Fatalf("duplicate execution: %s", id)
		}

		if _, exists := result.Outputs[id]; !exists {
			t.Fatalf("missing output: %s", id)
		}

		positions[id] = index
	}

	for _, edge := range g.Edges() {
		from, fromExists := positions[edge.From]
		to, toExists := positions[edge.To]

		if !fromExists || !toExists {
			t.Fatalf("missing node for edge: %+v", edge)
		}

		if from >= to {
			t.Fatalf(
				"invalid execution order: %s -> %s",
				edge.From,
				edge.To,
			)
		}
	}
}

func TestExecuteConcurrent(t *testing.T) {
	g := newTestGraph(t)

	executor := newTestExecutor(t, g)

	result, err := executor.ExecuteConcurrent(
		context.Background(),
		SchedulerConfig{
			MaxConcurrent: 2,
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	expected := map[string]any{
		"A": "A",
		"B": "B",
		"C": "C",
		"D": "D",
	}

	if !reflect.DeepEqual(result.Outputs, expected) {
		t.Fatalf(
			"want %+v, got %+v",
			expected,
			result.Outputs,
		)
	}

	assertConcurrentDependencyOrder(t, g, result)
}

func TestConcurrentInvalidConfig(t *testing.T) {
	executor := newTestExecutor(
		t,
		newTestGraph(t),
	)

	for _, maxConcurrent := range []int{0, -1, -10} {
		t.Run(fmt.Sprint(maxConcurrent), func(t *testing.T) {
			_, err := executor.ExecuteConcurrent(
				context.Background(),
				SchedulerConfig{
					MaxConcurrent: maxConcurrent,
				},
			)

			if !errors.Is(err, ErrInvalidConcurrency) {
				t.Fatalf(
					"want ErrInvalidConcurrency, got %v",
					err,
				)
			}
		})
	}
}

func TestConcurrentIndependentNodes(t *testing.T) {
	g := NewGraph()

	started := make(chan string, 2)
	release := make(chan struct{})

	for _, id := range []string{"A", "B"} {
		addExecutorTestNode(
			t,
			g,
			id,
			func(
				ctx context.Context,
				input NodeInput,
			) (any, error) {
				started <- id

				select {
				case <-release:
					return id, nil

				case <-ctx.Done():
					return nil, ctx.Err()
				}
			},
		)
	}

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

	// 两个节点必须同时进入执行状态。
	first := receiveSchedulerTestValue(t, started)
	second := receiveSchedulerTestValue(t, started)

	if first == second {
		t.Fatal("expected two different nodes")
	}

	close(release)

	outcome := receiveSchedulerTestValue(t, done)

	if outcome.err != nil {
		t.Fatal(outcome.err)
	}

	if len(outcome.result.Outputs) != 2 {
		t.Fatal("expected two successful outputs")
	}
}

func TestConcurrentNoLayerBarrier(t *testing.T) {
	g := NewGraph()

	bStarted := make(chan struct{})
	cStarted := make(chan struct{})

	addExecutorTestNode(
		t,
		g,
		"A",
		func(
			ctx context.Context,
			input NodeInput,
		) (any, error) {
			// 确保 B 已经启动后，A 才完成。
			select {
			case <-bStarted:
				return 10, nil

			case <-ctx.Done():
				return nil, ctx.Err()
			}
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
			close(bStarted)

			// B 必须等待 C 启动才能完成。
			select {
			case <-cStarted:
				return "B", nil

			case <-ctx.Done():
				return nil, ctx.Err()
			}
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
			if !ok || value != 10 {
				return nil, errors.New("invalid dependency input")
			}

			close(cStarted)

			return value * 2, nil
		},
	)

	// C 只依赖 A，不依赖 B。
	addTestEdges(
		t,
		g,
		Edge{From: "A", To: "C"},
	)

	executor := newTestExecutor(t, g)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		schedulerTestTimeout,
	)
	defer cancel()

	result, err := executor.ExecuteConcurrent(
		ctx,
		SchedulerConfig{
			MaxConcurrent: 2,
		},
	)
	if err != nil {
		t.Fatalf("scheduler may contain a layer barrier: %v", err)
	}

	if result.Outputs["C"] != 20 {
		t.Fatal("unexpected C output")
	}

	assertConcurrentDependencyOrder(t, g, result)
}

func TestConcurrentMaxConcurrency(t *testing.T) {
	g := NewGraph()

	const (
		nodeCount     = 12
		maxConcurrent = 3
	)

	var running atomic.Int32
	var peak atomic.Int32

	started := make(chan struct{}, nodeCount)
	release := make(chan struct{})

	for i := 0; i < nodeCount; i++ {
		id := fmt.Sprintf("node-%02d", i)

		addExecutorTestNode(
			t,
			g,
			id,
			func(
				ctx context.Context,
				input NodeInput,
			) (any, error) {
				current := running.Add(1)

				defer running.Add(-1)

				for {
					previous := peak.Load()

					if current <= previous {
						break
					}

					if peak.CompareAndSwap(
						previous,
						current,
					) {
						break
					}
				}

				started <- struct{}{}

				select {
				case <-release:
					return id, nil

				case <-ctx.Done():
					return nil, ctx.Err()
				}
			},
		)
	}

	executor := newTestExecutor(t, g)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		schedulerTestTimeout,
	)
	defer cancel()

	done := startConcurrentExecution(
		ctx,
		executor,
		maxConcurrent,
	)

	// 必须能够充分利用三个并发额度。
	for i := 0; i < maxConcurrent; i++ {
		receiveSchedulerTestValue(t, started)
	}

	if running.Load() != maxConcurrent {
		t.Fatalf(
			"want %d running nodes, got %d",
			maxConcurrent,
			running.Load(),
		)
	}

	close(release)

	outcome := receiveSchedulerTestValue(t, done)

	if outcome.err != nil {
		t.Fatal(outcome.err)
	}

	if peak.Load() != maxConcurrent {
		t.Fatalf(
			"want peak concurrency %d, got %d",
			maxConcurrent,
			peak.Load(),
		)
	}

	if running.Load() != 0 {
		t.Fatal("workers have not exited")
	}

	if len(outcome.result.Outputs) != nodeCount {
		t.Fatal("not all nodes completed")
	}
}

func TestConcurrentDiamondGraph(t *testing.T) {
	g := NewGraph()

	//       A = 10
	//      /      \
	//   B = 20   C = 30
	//      \      /
	//       D = 50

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
				return nil, errors.New("invalid dependency count")
			}

			b, bOK := input["B"].(int)
			c, cOK := input["C"].(int)

			if !bOK || !cOK {
				return nil, errors.New("dependencies not ready")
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

	result, err := executor.ExecuteConcurrent(
		context.Background(),
		SchedulerConfig{
			MaxConcurrent: 2,
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	expected := map[string]any{
		"A": 10,
		"B": 20,
		"C": 30,
		"D": 50,
	}

	if !reflect.DeepEqual(result.Outputs, expected) {
		t.Fatalf(
			"want %+v, got %+v",
			expected,
			result.Outputs,
		)
	}

	assertConcurrentDependencyOrder(t, g, result)
}

func TestConcurrentFailFast(t *testing.T) {
	g := NewGraph()

	expectedErr := errors.New("node B failed")

	addTestNodes(t, g, "A")

	addExecutorTestNode(
		t,
		g,
		"B",
		func(
			ctx context.Context,
			input NodeInput,
		) (any, error) {
			return "failed output", expectedErr
		},
	)

	var cCalls atomic.Int32

	addExecutorTestNode(
		t,
		g,
		"C",
		func(
			ctx context.Context,
			input NodeInput,
		) (any, error) {
			cCalls.Add(1)

			return "C", nil
		},
	)

	addTestEdges(
		t,
		g,
		Edge{From: "A", To: "B"},
		Edge{From: "B", To: "C"},
	)

	executor := newTestExecutor(t, g)

	result, err := executor.ExecuteConcurrent(
		context.Background(),
		SchedulerConfig{
			MaxConcurrent: 2,
		},
	)

	if !errors.Is(err, expectedErr) {
		t.Fatalf("want %v, got %v", expectedErr, err)
	}

	if !strings.Contains(err.Error(), `"B"`) {
		t.Fatal("error should contain failed node ID")
	}

	if cCalls.Load() != 0 {
		t.Fatal("downstream node should not execute")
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

func TestConcurrentCancelSibling(t *testing.T) {
	g := NewGraph()

	expectedErr := errors.New("primary node failed")

	bStarted := make(chan struct{})
	bCanceled := make(chan struct{})

	addExecutorTestNode(
		t,
		g,
		"A",
		func(
			ctx context.Context,
			input NodeInput,
		) (any, error) {
			select {
			case <-bStarted:
				return nil, expectedErr

			case <-ctx.Done():
				return nil, ctx.Err()
			}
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
			close(bStarted)

			<-ctx.Done()

			close(bCanceled)

			return nil, ctx.Err()
		},
	)

	var cCalls atomic.Int32

	addExecutorTestNode(
		t,
		g,
		"C",
		func(
			ctx context.Context,
			input NodeInput,
		) (any, error) {
			cCalls.Add(1)

			return "C", nil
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
		SchedulerConfig{
			MaxConcurrent: 2,
		},
	)

	if !errors.Is(err, expectedErr) {
		t.Fatalf("want %v, got %v", expectedErr, err)
	}

	select {
	case <-bCanceled:
	default:
		t.Fatal("sibling node was not canceled")
	}

	if cCalls.Load() != 0 {
		t.Fatal("scheduler started new nodes after failure")
	}

	if len(result.Outputs) != 0 {
		t.Fatal("unexpected successful outputs")
	}

	if ctx.Err() != nil {
		t.Fatal("scheduler should not cancel parent context")
	}
}

func TestConcurrentDrain(t *testing.T) {
	g := NewGraph()

	expectedErr := errors.New("node A failed")

	bStarted := make(chan struct{})
	bCanceled := make(chan struct{})
	releaseB := make(chan struct{})

	var bExited atomic.Bool

	var releaseOnce sync.Once

	release := func() {
		releaseOnce.Do(func() {
			close(releaseB)
		})
	}

	defer release()

	addExecutorTestNode(
		t,
		g,
		"A",
		func(
			ctx context.Context,
			input NodeInput,
		) (any, error) {
			select {
			case <-bStarted:
				return nil, expectedErr

			case <-ctx.Done():
				return nil, ctx.Err()
			}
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
			defer bExited.Store(true)

			close(bStarted)

			<-ctx.Done()

			close(bCanceled)

			// 模拟节点收到取消后仍需要清理资源。
			<-releaseB

			// 模拟节点忽略取消并返回成功。
			return "must not commit", nil
		},
	)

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

	receiveSchedulerTestValue(t, bCanceled)

	// B 尚未结束，Scheduler 不应提前返回。
	select {
	case <-done:
		t.Fatal("scheduler returned before worker exited")

	case <-time.After(30 * time.Millisecond):
	}

	release()

	outcome := receiveSchedulerTestValue(t, done)

	if !errors.Is(outcome.err, expectedErr) {
		t.Fatalf("unexpected error: %v", outcome.err)
	}

	if !bExited.Load() {
		t.Fatal("worker has not exited")
	}

	if _, exists := outcome.result.Outputs["B"]; exists {
		t.Fatal("late result should not be committed")
	}

	if len(outcome.result.ExecutionOrder) != 0 {
		t.Fatal("unexpected successful execution order")
	}
}

func TestConcurrentContext(t *testing.T) {
	t.Run("already canceled", func(t *testing.T) {
		g := NewGraph()

		var calls atomic.Int32

		addExecutorTestNode(
			t,
			g,
			"A",
			func(
				ctx context.Context,
				input NodeInput,
			) (any, error) {
				calls.Add(1)

				return "A", nil
			},
		)

		executor := newTestExecutor(t, g)

		ctx, cancel := context.WithCancel(
			context.Background(),
		)

		cancel()

		result, err := executor.ExecuteConcurrent(
			ctx,
			SchedulerConfig{
				MaxConcurrent: 2,
			},
		)

		if !errors.Is(err, context.Canceled) {
			t.Fatalf("unexpected error: %v", err)
		}

		if calls.Load() != 0 {
			t.Fatal("canceled graph should not execute")
		}

		if len(result.Outputs) != 0 {
			t.Fatal("expected empty outputs")
		}
	})

	t.Run("canceled during execution", func(t *testing.T) {
		g := NewGraph()

		started := make(chan struct{}, 2)

		var exited atomic.Int32

		for _, id := range []string{"A", "B"} {
			addExecutorTestNode(
				t,
				g,
				id,
				func(
					ctx context.Context,
					input NodeInput,
				) (any, error) {
					defer exited.Add(1)

					started <- struct{}{}

					<-ctx.Done()

					return nil, ctx.Err()
				},
			)
		}

		var cCalls atomic.Int32

		addExecutorTestNode(
			t,
			g,
			"C",
			func(
				ctx context.Context,
				input NodeInput,
			) (any, error) {
				cCalls.Add(1)

				return "C", nil
			},
		)

		executor := newTestExecutor(t, g)

		ctx, cancel := context.WithCancel(
			context.Background(),
		)
		defer cancel()

		done := startConcurrentExecution(
			ctx,
			executor,
			2,
		)

		receiveSchedulerTestValue(t, started)
		receiveSchedulerTestValue(t, started)

		cancel()

		outcome := receiveSchedulerTestValue(t, done)

		if !errors.Is(outcome.err, context.Canceled) {
			t.Fatalf("unexpected error: %v", outcome.err)
		}

		if exited.Load() != 2 {
			t.Fatal("running workers have not exited")
		}

		if cCalls.Load() != 0 {
			t.Fatal("scheduler dispatched node after cancellation")
		}

		if len(outcome.result.Outputs) != 0 {
			t.Fatal("unexpected outputs")
		}
	})

	t.Run("context value propagation", func(t *testing.T) {
		g := NewGraph()

		type contextKey string

		key := contextKey("request-id")

		ctx := context.WithValue(
			context.Background(),
			key,
			"request-001",
		)

		addExecutorTestNode(
			t,
			g,
			"A",
			func(
				ctx context.Context,
				input NodeInput,
			) (any, error) {
				if ctx.Value(key) != "request-001" {
					return nil, errors.New("context value lost")
				}

				return "OK", nil
			},
		)

		executor := newTestExecutor(t, g)

		result, err := executor.ExecuteConcurrent(
			ctx,
			SchedulerConfig{
				MaxConcurrent: 2,
			},
		)
		if err != nil {
			t.Fatal(err)
		}

		if result.Outputs["A"] != "OK" {
			t.Fatal("unexpected output")
		}
	})
}

func TestConcurrentReusable(t *testing.T) {
	g := NewGraph()

	var calls atomic.Int32

	addExecutorTestNode(
		t,
		g,
		"A",
		func(
			ctx context.Context,
			input NodeInput,
		) (any, error) {
			return int(calls.Add(1)), nil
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

			return value * 10, nil
		},
	)

	addTestEdges(
		t,
		g,
		Edge{From: "A", To: "B"},
	)

	executor := newTestExecutor(t, g)

	config := SchedulerConfig{
		MaxConcurrent: 2,
	}

	first, err := executor.ExecuteConcurrent(
		context.Background(),
		config,
	)
	if err != nil {
		t.Fatal(err)
	}

	first.Outputs["A"] = 100
	first.Outputs["extra"] = "modified"
	first.ExecutionOrder[0] = "modified"

	second, err := executor.ExecuteConcurrent(
		context.Background(),
		config,
	)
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
		t.Fatalf(
			"want %+v, got %+v",
			expected,
			second,
		)
	}

	if first.Outputs["B"] != 10 {
		t.Fatal("first execution result was modified")
	}

	expectedDegrees := map[string]int{
		"A": 0,
		"B": 1,
	}

	if !reflect.DeepEqual(
		executor.graph.InDegrees(),
		expectedDegrees,
	) {
		t.Fatal("compiled graph in-degrees were modified")
	}
}

func TestConcurrentMultipleRuns(t *testing.T) {
	g := NewGraph()

	var calls atomic.Int32

	addExecutorTestNode(
		t,
		g,
		"A",
		func(
			ctx context.Context,
			input NodeInput,
		) (any, error) {
			return int(calls.Add(1)), nil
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
				return nil, errors.New("invalid dependency")
			}

			return value * 10, nil
		},
	)

	addTestEdges(
		t,
		g,
		Edge{From: "A", To: "B"},
	)

	executor := newTestExecutor(t, g)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		schedulerTestTimeout,
	)
	defer cancel()

	const runCount = 20

	results := make(
		[]<-chan concurrentTestResult,
		0,
		runCount,
	)

	// 并发复用同一个 Executor。
	for i := 0; i < runCount; i++ {
		results = append(
			results,
			startConcurrentExecution(ctx, executor, 2),
		)
	}

	seen := make(map[int]bool)

	for _, done := range results {
		outcome := receiveSchedulerTestValue(t, done)

		if outcome.err != nil {
			t.Fatal(outcome.err)
		}

		a, ok := outcome.result.Outputs["A"].(int)
		if !ok {
			t.Fatal("invalid A output")
		}

		if seen[a] {
			t.Fatal("duplicate run output")
		}

		seen[a] = true

		if outcome.result.Outputs["B"] != a*10 {
			t.Fatal("dependency output leaked across runs")
		}

		assertConcurrentDependencyOrder(
			t,
			g,
			outcome.result,
		)
	}

	if calls.Load() != runCount {
		t.Fatalf(
			"want %d calls, got %d",
			runCount,
			calls.Load(),
		)
	}
}

func TestConcurrentSingleWorker(t *testing.T) {
	g := newTestGraph(t)

	executor := newTestExecutor(t, g)

	sequential, err := executor.Execute(
		context.Background(),
	)
	if err != nil {
		t.Fatal(err)
	}

	concurrent, err := executor.ExecuteConcurrent(
		context.Background(),
		SchedulerConfig{
			MaxConcurrent: 1,
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	// 单并发调度应与原有 FIFO 拓扑执行结果一致。
	if !sameGraphResultData(sequential, concurrent) {
		t.Fatalf(
			"sequential=%+v concurrent=%+v",
			sequential,
			concurrent,
		)
	}

	expected := map[string]NodeStatus{
		"A": NodeSucceeded,
		"B": NodeSucceeded,
		"C": NodeSucceeded,
		"D": NodeSucceeded,
	}

	assertNodeStatuses(t, sequential, expected)
	assertNodeStatuses(t, concurrent, expected)
}

func TestConcurrentInputIsolation(t *testing.T) {
	g := NewGraph()

	inputModified := make(chan struct{})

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
			input["A"] = 100
			input["extra"] = "modified"

			delete(input, "A")

			close(inputModified)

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
			// 等待 B 修改自己的 NodeInput。
			select {
			case <-inputModified:
			case <-ctx.Done():
				return nil, ctx.Err()
			}

			expected := NodeInput{
				"A": 10,
			}

			if !reflect.DeepEqual(input, expected) {
				return nil, fmt.Errorf(
					"node input polluted: %+v",
					input,
				)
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

	ctx, cancel := context.WithTimeout(
		context.Background(),
		schedulerTestTimeout,
	)
	defer cancel()

	result, err := executor.ExecuteConcurrent(
		ctx,
		SchedulerConfig{
			MaxConcurrent: 2,
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	if result.Outputs["A"] != 10 {
		t.Fatal("upstream output was modified")
	}

	if result.Outputs["C"] != 10 {
		t.Fatal("unexpected C output")
	}

	if _, exists := result.Outputs["extra"]; exists {
		t.Fatal("unexpected output")
	}
}

func TestConcurrentNilOutput(t *testing.T) {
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
			value, exists := input["A"]

			if !exists {
				return nil, errors.New("dependency missing")
			}

			if value != nil {
				return nil, errors.New("expected nil output")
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

	result, err := executor.ExecuteConcurrent(
		context.Background(),
		SchedulerConfig{
			MaxConcurrent: 2,
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	value, exists := result.Outputs["A"]

	if !exists || value != nil {
		t.Fatal("nil output was lost")
	}

	if result.Outputs["B"] != "OK" {
		t.Fatal("unexpected downstream output")
	}
}

func TestConcurrentExcessCapacity(t *testing.T) {
	g := NewGraph()

	addTestNodes(t, g, "A", "B")

	executor := newTestExecutor(t, g)

	result, err := executor.ExecuteConcurrent(
		context.Background(),
		SchedulerConfig{
			MaxConcurrent: 100,
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	if len(result.Outputs) != 2 {
		t.Fatal("expected two completed nodes")
	}
}

func TestConcurrentStalled(t *testing.T) {
	g := NewGraph()

	addTestNodes(t, g, "A")

	compiled, err := g.Compile()
	if err != nil {
		t.Fatal(err)
	}

	executor, err := NewExecutor(compiled)
	if err != nil {
		t.Fatal(err)
	}

	// 人为破坏内部入度表，模拟异常调度状态。
	// 正常编译流程不会产生这种结构。
	compiled.inDegrees["A"] = 1

	result, err := executor.ExecuteConcurrent(
		context.Background(),
		SchedulerConfig{
			MaxConcurrent: 2,
		},
	)

	if !errors.Is(err, ErrSchedulerStalled) {
		t.Fatalf("want ErrSchedulerStalled, got %v", err)
	}

	if len(result.Outputs) != 0 {
		t.Fatal("unexpected outputs")
	}
}

func TestConcurrentServiceDiagnosis(t *testing.T) {
	g := NewGraph()

	type PortStatus struct {
		Port     int
		Occupied bool
	}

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
			log, logOK := input["read_log"].(string)

			status, statusOK := input["check_port"].(PortStatus)

			if !logOK || !statusOK {
				return nil, errors.New("invalid diagnosis evidence")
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

	result, err := executor.ExecuteConcurrent(
		context.Background(),
		SchedulerConfig{
			MaxConcurrent: 2,
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	if result.Outputs["diagnosis"] != "port conflict" {
		t.Fatalf("unexpected diagnosis: %+v", result.Outputs)
	}

	assertConcurrentDependencyOrder(t, g, result)
}

func TestConcurrentNodeStates(t *testing.T) {
	g := newTestGraph(t)

	executor := newTestExecutor(t, g)

	result, err := executor.ExecuteConcurrent(
		context.Background(),
		SchedulerConfig{
			MaxConcurrent: 2,
		},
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

func TestConcurrentFailureStates(t *testing.T) {
	g := NewGraph()

	expectedErr := errors.New("database query failed")

	bStarted := make(chan struct{})

	var bExited atomic.Bool
	var cCalls atomic.Int32

	// A 成功完成。
	addTestNodes(t, g, "A")

	// B 在执行过程中等待取消。
	addExecutorTestNode(
		t,
		g,
		"B",
		func(
			ctx context.Context,
			input NodeInput,
		) (any, error) {
			defer bExited.Store(true)

			close(bStarted)

			<-ctx.Done()

			return nil, ctx.Err()
		},
	)

	// C 依赖 D，因此不应该执行。
	addExecutorTestNode(
		t,
		g,
		"C",
		func(
			ctx context.Context,
			input NodeInput,
		) (any, error) {
			cCalls.Add(1)

			return "C", nil
		},
	)

	// D 在 A 完成且 B 已启动后失败。
	addExecutorTestNode(
		t,
		g,
		"D",
		func(
			ctx context.Context,
			input NodeInput,
		) (any, error) {
			select {
			case <-bStarted:
				return nil, expectedErr

			case <-ctx.Done():
				return nil, ctx.Err()
			}
		},
	)

	// A -> D -> C
	// B 为独立节点。
	addTestEdges(
		t,
		g,
		Edge{From: "A", To: "D"},
		Edge{From: "D", To: "C"},
	)

	executor := newTestExecutor(t, g)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		schedulerTestTimeout,
	)
	defer cancel()

	result, err := executor.ExecuteConcurrent(
		ctx,
		SchedulerConfig{
			MaxConcurrent: 2,
		},
	)

	if !errors.Is(err, expectedErr) {
		t.Fatalf("unexpected error: %v", err)
	}

	assertNodeStatuses(
		t,
		result,
		map[string]NodeStatus{
			"A": NodeSucceeded,
			"B": NodeCanceled,
			"C": NodeSkipped,
			"D": NodeFailed,
		},
	)

	if !errors.Is(
		result.NodeStates["D"].Err,
		expectedErr,
	) {
		t.Fatal("failed node error was lost")
	}

	if !errors.Is(
		result.NodeStates["B"].Err,
		context.Canceled,
	) {
		t.Fatal("canceled node error was lost")
	}

	if !bExited.Load() {
		t.Fatal("worker B has not exited")
	}

	if cCalls.Load() != 0 {
		t.Fatal("skipped node was executed")
	}

	if len(result.Outputs) != 1 {
		t.Fatal("expected one successful output")
	}

	if !reflect.DeepEqual(
		result.ExecutionOrder,
		[]string{"A"},
	) {
		t.Fatal("unexpected execution order")
	}
}

func TestConcurrentCanceledStates(t *testing.T) {
	g := NewGraph()

	started := make(chan struct{}, 2)

	for _, id := range []string{"A", "B"} {
		addExecutorTestNode(
			t,
			g,
			id,
			func(
				ctx context.Context,
				input NodeInput,
			) (any, error) {
				started <- struct{}{}

				<-ctx.Done()

				return "discarded output", nil
			},
		)
	}

	addTestNodes(t, g, "C")

	executor := newTestExecutor(t, g)

	ctx, cancel := context.WithCancel(
		context.Background(),
	)
	defer cancel()

	done := startConcurrentExecution(
		ctx,
		executor,
		2,
	)

	receiveSchedulerTestValue(t, started)
	receiveSchedulerTestValue(t, started)

	cancel()

	outcome := receiveSchedulerTestValue(t, done)

	if !errors.Is(outcome.err, context.Canceled) {
		t.Fatalf("unexpected error: %v", outcome.err)
	}

	assertNodeStatuses(
		t,
		outcome.result,
		map[string]NodeStatus{
			"A": NodeCanceled,
			"B": NodeCanceled,
			"C": NodeSkipped,
		},
	)

	if len(outcome.result.Outputs) != 0 {
		t.Fatal("canceled outputs should not be committed")
	}

	for _, id := range []string{"A", "B"} {
		if !errors.Is(
			outcome.result.NodeStates[id].Err,
			context.Canceled,
		) {
			t.Fatalf("missing cancellation error: %s", id)
		}
	}
}

func TestConcurrentAlreadyCanceledStates(t *testing.T) {
	executor := newTestExecutor(
		t,
		newTestGraph(t),
	)

	ctx, cancel := context.WithCancel(
		context.Background(),
	)

	cancel()

	result, err := executor.ExecuteConcurrent(
		ctx,
		SchedulerConfig{
			MaxConcurrent: 2,
		},
	)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("unexpected error: %v", err)
	}

	assertNodeStatuses(
		t,
		result,
		map[string]NodeStatus{
			"A": NodeSkipped,
			"B": NodeSkipped,
			"C": NodeSkipped,
			"D": NodeSkipped,
		},
	)
}

func TestConcurrentStateIsolation(t *testing.T) {
	g := newTestGraph(t)

	executor := newTestExecutor(t, g)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		schedulerTestTimeout,
	)
	defer cancel()

	firstDone := startConcurrentExecution(
		ctx,
		executor,
		2,
	)

	secondDone := startConcurrentExecution(
		ctx,
		executor,
		2,
	)

	first := receiveSchedulerTestValue(t, firstDone)
	second := receiveSchedulerTestValue(t, secondDone)

	if first.err != nil {
		t.Fatal(first.err)
	}

	if second.err != nil {
		t.Fatal(second.err)
	}

	expected := map[string]NodeStatus{
		"A": NodeSucceeded,
		"B": NodeSucceeded,
		"C": NodeSucceeded,
		"D": NodeSucceeded,
	}

	assertNodeStatuses(t, first.result, expected)
	assertNodeStatuses(t, second.result, expected)

	// 修改第一次执行的节点状态。
	first.result.NodeStates["A"] = NodeState{
		ID:     "modified",
		Status: NodeFailed,
	}

	delete(first.result.NodeStates, "B")

	// 第二次执行结果不受影响。
	assertNodeStatuses(t, second.result, expected)

	third, err := executor.ExecuteConcurrent(
		ctx,
		SchedulerConfig{
			MaxConcurrent: 2,
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	assertNodeStatuses(t, third, expected)
}

func TestConcurrentNodeContext(t *testing.T) {
	g := NewGraph()

	type requestKey struct{}

	for _, id := range []string{"A", "B", "C"} {
		addExecutorTestNode(
			t,
			g,
			id,
			func(
				ctx context.Context,
				input NodeInput,
			) (any, error) {
				actualID, exists := NodeIDFromContext(ctx)

				if !exists || actualID != id {
					return nil, fmt.Errorf(
						"want node ID %s, got %s",
						id,
						actualID,
					)
				}

				if ctx.Value(requestKey{}) != "request-001" {
					return nil, errors.New(
						"parent context value lost",
					)
				}

				return ctx, nil
			},
		)
	}

	executor := newTestExecutor(t, g)

	parent := context.WithValue(
		context.Background(),
		requestKey{},
		"request-001",
	)

	result, err := executor.ExecuteConcurrent(
		parent,
		SchedulerConfig{
			MaxConcurrent: 3,
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	contexts := make(map[context.Context]bool)

	for _, id := range []string{"A", "B", "C"} {
		nodeCtx, ok := result.Outputs[id].(context.Context)
		if !ok {
			t.Fatal("invalid node context output")
		}

		if contexts[nodeCtx] {
			t.Fatal("nodes shared the same context")
		}

		contexts[nodeCtx] = true

		if !errors.Is(nodeCtx.Err(), context.Canceled) {
			t.Fatal("node context was not released")
		}
	}

	if parent.Err() != nil {
		t.Fatal("parent context was canceled")
	}

	if _, exists := NodeIDFromContext(parent); exists {
		t.Fatal("parent context was polluted")
	}
}
