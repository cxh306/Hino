package runtime

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"hino/framework/graph"
	"hino/framework/runnable"
)

func mockDAGTaskFactory(
	task DAGTask,
) (runnable.Runnable[graph.NodeInput, any], error) {
	return runnable.RunnableFunc[graph.NodeInput, any](
		func(
			ctx context.Context,
			input graph.NodeInput,
		) (any, error) {
			return task.ID, nil
		},
	), nil
}

func TestCompileDAGPlan(t *testing.T) {
	compiled, err := compileDAGPlan(
		newTestDAGPlan(),
		mockDAGTaskFactory,
	)
	if err != nil {
		t.Fatal(err)
	}

	if len(compiled.Nodes()) != 4 {
		t.Fatal("unexpected node count")
	}

	expectedDegrees := map[string]int{
		"read_config": 0,
		"read_log":    0,
		"check_port":  1,
		"diagnosis":   2,
	}

	if !reflect.DeepEqual(
		compiled.InDegrees(),
		expectedDegrees,
	) {
		t.Fatalf(
			"unexpected in-degrees: %v",
			compiled.InDegrees(),
		)
	}

	expectedOrder := []string{
		"read_config",
		"read_log",
		"check_port",
		"diagnosis",
	}

	if !reflect.DeepEqual(
		compiled.TopologicalOrder(),
		expectedOrder,
	) {
		t.Fatalf(
			"unexpected topological order: %v",
			compiled.TopologicalOrder(),
		)
	}

	expectedDependencies := []string{
		"check_port",
		"read_log",
	}

	if !reflect.DeepEqual(
		compiled.Dependencies("diagnosis"),
		expectedDependencies,
	) {
		t.Fatal("incorrect dependencies")
	}
}

func TestCompileDAGPlanInvalid(t *testing.T) {
	plan := newTestDAGPlan()

	plan.Tasks[0].Goal = ""

	calls := 0

	factory := func(
		task DAGTask,
	) (runnable.Runnable[graph.NodeInput, any], error) {
		calls++

		return mockDAGTaskFactory(task)
	}

	_, err := compileDAGPlan(plan, factory)

	if !errors.Is(err, ErrInvalidDAGPlan) {
		t.Fatalf("unexpected error: %v", err)
	}

	if calls != 0 {
		t.Fatal("factory should not run for invalid plan")
	}
}

func TestCompileDAGPlanCycle(t *testing.T) {
	plan := DAGPlan{
		Tasks: []DAGTask{
			{
				ID:        "A",
				Goal:      "execute A",
				DependsOn: []string{"C"},
			},
			{
				ID:        "B",
				Goal:      "execute B",
				DependsOn: []string{"A"},
			},
			{
				ID:        "C",
				Goal:      "execute C",
				DependsOn: []string{"B"},
			},
		},
	}

	_, err := compileDAGPlan(
		plan,
		mockDAGTaskFactory,
	)

	if !errors.Is(err, graph.ErrCycleDetected) {
		t.Fatalf(
			"want ErrCycleDetected, got %v",
			err,
		)
	}
}

func TestCompileDAGPlanNilFactory(t *testing.T) {
	_, err := compileDAGPlan(
		newTestDAGPlan(),
		nil,
	)

	if !errors.Is(err, ErrNilDAGTaskFactory) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestCompileDAGPlanFactoryError(t *testing.T) {
	expectedErr := errors.New("create component failed")

	factory := func(
		task DAGTask,
	) (runnable.Runnable[graph.NodeInput, any], error) {
		if task.ID == "read_log" {
			return nil, expectedErr
		}

		return mockDAGTaskFactory(task)
	}

	_, err := compileDAGPlan(
		newTestDAGPlan(),
		factory,
	)

	if !errors.Is(err, expectedErr) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestCompileDAGPlanNilComponent(t *testing.T) {
	factory := func(
		task DAGTask,
	) (runnable.Runnable[graph.NodeInput, any], error) {
		return nil, nil
	}

	_, err := compileDAGPlan(
		newTestDAGPlan(),
		factory,
	)

	if !errors.Is(err, graph.ErrNilComponent) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestCompileDAGPlanForwardReference(t *testing.T) {
	plan := DAGPlan{
		Tasks: []DAGTask{
			{
				ID:        "C",
				Goal:      "execute C",
				DependsOn: []string{"B"},
			},
			{
				ID:        "B",
				Goal:      "execute B",
				DependsOn: []string{"A"},
			},
			{
				ID:        "A",
				Goal:      "execute A",
				DependsOn: []string{},
			},
		},
	}

	compiled, err := compileDAGPlan(
		plan,
		mockDAGTaskFactory,
	)
	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(
		compiled.TopologicalOrder(),
		[]string{"A", "B", "C"},
	) {
		t.Fatal("incorrect topological order")
	}
}

func TestCompileDAGPlanDoesNotExecute(t *testing.T) {
	var calls atomic.Int32

	factory := func(
		task DAGTask,
	) (runnable.Runnable[graph.NodeInput, any], error) {
		return runnable.RunnableFunc[graph.NodeInput, any](
			func(
				ctx context.Context,
				input graph.NodeInput,
			) (any, error) {
				calls.Add(1)

				return task.ID, nil
			},
		), nil
	}

	compiled, err := compileDAGPlan(
		newTestDAGPlan(),
		factory,
	)
	if err != nil {
		t.Fatal(err)
	}

	if calls.Load() != 0 {
		t.Fatal("graph compilation should not execute tasks")
	}

	executor, err := graph.NewExecutor(compiled)
	if err != nil {
		t.Fatal(err)
	}

	_, err = executor.ExecuteConcurrent(
		context.Background(),
		graph.SchedulerConfig{
			MaxConcurrent: 2,
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	if calls.Load() != 4 {
		t.Fatalf(
			"want 4 task executions, got %d",
			calls.Load(),
		)
	}
}

func TestCompileDAGPlanExecution(t *testing.T) {
	plan := newTestDAGPlan()

	type PortStatus struct {
		Port     int
		Occupied bool
	}

	factory := func(
		task DAGTask,
	) (runnable.Runnable[graph.NodeInput, any], error) {
		return runnable.RunnableFunc[graph.NodeInput, any](
			func(
				ctx context.Context,
				input graph.NodeInput,
			) (any, error) {
				switch task.ID {
				case "read_config":
					return 8080, nil

				case "read_log":
					return "bind address already in use", nil

				case "check_port":
					port, ok := input["read_config"].(int)

					if !ok {
						return nil, errors.New(
							"missing port configuration",
						)
					}

					return PortStatus{
						Port:     port,
						Occupied: true,
					}, nil

				case "diagnosis":
					if len(input) != 2 {
						return nil, errors.New(
							"invalid diagnosis dependencies",
						)
					}

					status, statusOK :=
						input["check_port"].(PortStatus)

					log, logOK :=
						input["read_log"].(string)

					if !statusOK || !logOK {
						return nil, errors.New(
							"missing diagnosis evidence",
						)
					}

					if status.Port == 8080 &&
						status.Occupied &&
						log == "bind address already in use" {
						return "port conflict", nil
					}

					return "unknown cause", nil

				default:
					return nil, fmt.Errorf(
						"unknown task: %s",
						task.ID,
					)
				}
			},
		), nil
	}

	compiled, err := compileDAGPlan(
		plan,
		factory,
	)
	if err != nil {
		t.Fatal(err)
	}

	executor, err := graph.NewExecutor(compiled)
	if err != nil {
		t.Fatal(err)
	}

	result, err := executor.ExecuteConcurrent(
		context.Background(),
		graph.SchedulerConfig{
			MaxConcurrent: 2,
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	if result.Outputs["diagnosis"] != "port conflict" {
		t.Fatalf(
			"unexpected diagnosis: %v",
			result.Outputs["diagnosis"],
		)
	}

	if len(result.Outputs) != 4 {
		t.Fatal("expected four task outputs")
	}

	for _, state := range result.NodeStates {
		if state.Status != graph.NodeSucceeded {
			t.Fatalf(
				"task %s did not succeed",
				state.ID,
			)
		}
	}
}

func TestCompileDAGPlanParallelExecution(t *testing.T) {
	plan := DAGPlan{
		Tasks: []DAGTask{
			{
				ID:   "A",
				Goal: "execute A",
			},
			{
				ID:   "B",
				Goal: "execute B",
			},
			{
				ID:        "C",
				Goal:      "merge A and B",
				DependsOn: []string{"A", "B"},
			},
		},
	}

	aStarted := make(chan struct{})
	bStarted := make(chan struct{})

	factory := func(
		task DAGTask,
	) (runnable.Runnable[graph.NodeInput, any], error) {
		return runnable.RunnableFunc[graph.NodeInput, any](
			func(
				ctx context.Context,
				input graph.NodeInput,
			) (any, error) {
				switch task.ID {
				case "A":
					close(aStarted)

					select {
					case <-bStarted:
						return 10, nil
					case <-ctx.Done():
						return nil, ctx.Err()
					}

				case "B":
					close(bStarted)

					select {
					case <-aStarted:
						return 20, nil
					case <-ctx.Done():
						return nil, ctx.Err()
					}

				case "C":
					a, aOK := input["A"].(int)
					b, bOK := input["B"].(int)

					if !aOK || !bOK {
						return nil, errors.New(
							"dependencies not ready",
						)
					}

					return a + b, nil

				default:
					return nil, errors.New("unknown task")
				}
			},
		), nil
	}

	compiled, err := compileDAGPlan(plan, factory)
	if err != nil {
		t.Fatal(err)
	}

	executor, err := graph.NewExecutor(compiled)
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(
		context.Background(),
		3*time.Second,
	)
	defer cancel()

	result, err := executor.ExecuteConcurrent(
		ctx,
		graph.SchedulerConfig{
			MaxConcurrent: 2,
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	if result.Outputs["C"] != 30 {
		t.Fatalf(
			"unexpected result: %v",
			result.Outputs,
		)
	}
}
