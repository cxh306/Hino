package graph

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

func alwaysActive(
	ctx context.Context,
	output any,
) (bool, error) {
	return true, nil
}

func alwaysInactive(
	ctx context.Context,
	output any,
) (bool, error) {
	return false, nil
}

func addTestConditionalEdge(
	t *testing.T,
	g *Graph,
	from string,
	to string,
	condition EdgeCondition,
) {
	t.Helper()

	if err := g.AddConditionalEdge(from, to, condition); err != nil {
		t.Fatal(err)
	}
}

func compileRoutingTestGraph(
	t *testing.T,
	g *Graph,
) *CompiledGraph {
	t.Helper()

	compiled, err := g.Compile()
	if err != nil {
		t.Fatal(err)
	}

	return compiled
}

func TestAddConditionalEdge(t *testing.T) {
	g := NewGraph()

	addTestNodes(t, g, "A", "B")

	addTestConditionalEdge(t, g, "A", "B", alwaysActive)

	edge := Edge{From: "A", To: "B"}

	if _, exists := g.edges[edge]; !exists {
		t.Fatal("missing edge")
	}

	if g.conditions[edge] == nil {
		t.Fatal("missing condition")
	}
}

func TestConditionalEdgeNil(t *testing.T) {
	g := NewGraph()

	addTestNodes(t, g, "A", "B")

	err := g.AddConditionalEdge("A", "B", nil)

	if !errors.Is(err, ErrNilCondition) {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(g.Edges()) != 0 {
		t.Fatal("invalid edge was registered")
	}
}

func TestConditionalEdgeDuplicate(t *testing.T) {
	g := NewGraph()

	addTestNodes(t, g, "A", "B", "C")

	addTestEdges(t, g, Edge{From: "A", To: "B"})

	err := g.AddConditionalEdge("A", "B", alwaysActive)

	if !errors.Is(err, ErrDuplicateEdge) {
		t.Fatalf("unexpected error: %v", err)
	}

	addTestConditionalEdge(t, g, "A", "C", alwaysActive)

	err = g.AddEdge("A", "C")

	if !errors.Is(err, ErrDuplicateEdge) {
		t.Fatalf("unexpected error: %v", err)
	}

	err = g.AddConditionalEdge("A", "C", alwaysInactive)

	if !errors.Is(err, ErrDuplicateEdge) {
		t.Fatalf("unexpected error: %v", err)
	}

	condition := g.conditions[Edge{From: "A", To: "C"}]

	active, err := condition(context.Background(), nil)

	if err != nil || !active {
		t.Fatal("original condition was replaced")
	}
}

func TestCompileConditionalEdge(t *testing.T) {
	g := NewGraph()

	addTestNodes(t, g, "A", "B")

	calls := 0

	addTestConditionalEdge(
		t, g, "A", "B",
		func(ctx context.Context, output any) (bool, error) {
			calls++
			return true, nil
		},
	)

	compiled := compileRoutingTestGraph(t, g)

	if calls != 0 {
		t.Fatal("compiler evaluated condition")
	}

	if compiled.InDegrees()["B"] != 1 {
		t.Fatal("invalid in-degree")
	}

	if !reflect.DeepEqual(
		compiled.TopologicalOrder(),
		[]string{"A", "B"},
	) {
		t.Fatal("invalid topological order")
	}
}

func TestCompileConditionalCycle(t *testing.T) {
	g := NewGraph()

	addTestNodes(t, g, "A", "B", "C")

	addTestEdges(
		t, g,
		Edge{From: "A", To: "B"},
		Edge{From: "B", To: "C"},
	)

	addTestConditionalEdge(t, g, "C", "A", alwaysInactive)

	_, err := g.Compile()

	if !errors.Is(err, ErrCycleDetected) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestCompileConditionIsolation(t *testing.T) {
	g := NewGraph()

	addTestNodes(t, g, "A", "B", "C")

	addTestConditionalEdge(t, g, "A", "B", alwaysActive)

	compiled := compileRoutingTestGraph(t, g)

	addTestConditionalEdge(t, g, "A", "C", alwaysInactive)

	edge := Edge{From: "A", To: "B"}

	g.conditions[edge] = alwaysInactive

	if len(compiled.conditions) != 1 {
		t.Fatal("compiled conditions were modified")
	}

	active, err := compiled.conditions[edge](
		context.Background(),
		nil,
	)

	if err != nil || !active {
		t.Fatal("compiled condition was replaced")
	}
}

func TestRoutingResolveOutgoing(t *testing.T) {
	g := NewGraph()

	addTestNodes(t, g, "A", "B", "C", "D")

	addTestConditionalEdge(t, g, "A", "B", alwaysActive)
	addTestConditionalEdge(t, g, "A", "C", alwaysInactive)

	addTestEdges(t, g, Edge{From: "A", To: "D"})

	compiled := compileRoutingTestGraph(t, g)

	state := newRoutingState(compiled)

	ready, err := state.resolveOutgoing(
		context.Background(),
		compiled,
		"A",
		NodeSucceeded,
		10,
	)
	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(ready, []string{"B", "C", "D"}) {
		t.Fatalf("unexpected ready nodes: %v", ready)
	}

	expected := map[Edge]edgeStatus{
		{From: "A", To: "B"}: edgeActive,
		{From: "A", To: "C"}: edgeInactive,
		{From: "A", To: "D"}: edgeActive,
	}

	if !reflect.DeepEqual(state.edges, expected) {
		t.Fatal("unexpected edge statuses")
	}

	for _, id := range []string{"B", "C", "D"} {
		if state.remaining[id] != 0 {
			t.Fatalf("node %s is not ready", id)
		}
	}
}

func TestRoutingActiveDependencies(t *testing.T) {
	g := NewGraph()

	addTestNodes(t, g, "A", "B", "C")

	addTestConditionalEdge(t, g, "A", "C", alwaysActive)
	addTestConditionalEdge(t, g, "B", "C", alwaysInactive)

	compiled := compileRoutingTestGraph(t, g)

	state := newRoutingState(compiled)

	ctx := context.Background()

	ready, err := state.resolveOutgoing(
		ctx, compiled, "A", NodeSucceeded, 10,
	)
	if err != nil {
		t.Fatal(err)
	}

	if len(ready) != 0 {
		t.Fatal("C should wait for B")
	}

	_, err = state.activeDependencies(compiled, "C")

	if !errors.Is(err, ErrDependencyNotReady) {
		t.Fatalf("unexpected error: %v", err)
	}

	ready, err = state.resolveOutgoing(
		ctx, compiled, "B", NodeSucceeded, 20,
	)
	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(ready, []string{"C"}) {
		t.Fatal("C should be ready")
	}

	dependencies, err := state.activeDependencies(compiled, "C")
	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(dependencies, []string{"A"}) {
		t.Fatalf("unexpected dependencies: %v", dependencies)
	}
}

func TestRoutingSkippedNode(t *testing.T) {
	g := NewGraph()

	addTestNodes(t, g, "A", "B")

	calls := 0

	addTestConditionalEdge(
		t, g, "A", "B",
		func(ctx context.Context, output any) (bool, error) {
			calls++
			return true, nil
		},
	)

	compiled := compileRoutingTestGraph(t, g)

	state := newRoutingState(compiled)

	_, err := state.resolveOutgoing(
		context.Background(),
		compiled,
		"A",
		NodeSkipped,
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}

	if calls != 0 {
		t.Fatal("skipped node evaluated condition")
	}

	if state.edges[Edge{From: "A", To: "B"}] != edgeInactive {
		t.Fatal("expected inactive edge")
	}
}

func TestRoutingConditionErrorAtomic(t *testing.T) {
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

	compiled := compileRoutingTestGraph(t, g)

	state := newRoutingState(compiled)

	_, err := state.resolveOutgoing(
		context.Background(),
		compiled,
		"A",
		NodeSucceeded,
		10,
	)

	if !errors.Is(err, ErrConditionEvaluation) ||
		!errors.Is(err, expectedErr) {
		t.Fatalf("unexpected error: %v", err)
	}

	for _, status := range state.edges {
		if status != edgePending {
			t.Fatal("routing state was partially committed")
		}
	}

	if state.remaining["B"] != 1 ||
		state.remaining["C"] != 1 {
		t.Fatal("remaining degrees were modified")
	}
}

func TestRoutingDuplicateResolution(t *testing.T) {
	g := NewGraph()

	addTestNodes(t, g, "A", "B")

	addTestEdges(t, g, Edge{From: "A", To: "B"})

	compiled := compileRoutingTestGraph(t, g)

	state := newRoutingState(compiled)

	ctx := context.Background()

	_, err := state.resolveOutgoing(
		ctx, compiled, "A", NodeSucceeded, 10,
	)
	if err != nil {
		t.Fatal(err)
	}

	_, err = state.resolveOutgoing(
		ctx, compiled, "A", NodeSucceeded, 10,
	)

	if !errors.Is(err, ErrEdgeAlreadyResolved) {
		t.Fatalf("unexpected error: %v", err)
	}

	if state.remaining["B"] != 0 {
		t.Fatal("edge was resolved twice")
	}
}

func TestRoutingInvalidNodeStatus(t *testing.T) {
	compiled := compileRoutingTestGraph(t, newTestGraph(t))

	state := newRoutingState(compiled)

	for _, status := range []NodeStatus{
		NodePending,
		NodeRunning,
		NodeFailed,
		NodeCanceled,
	} {
		_, err := state.resolveOutgoing(
			context.Background(),
			compiled,
			"A",
			status,
			nil,
		)

		if !errors.Is(err, ErrInvalidRoutingStatus) {
			t.Fatalf("unexpected error: %v", err)
		}
	}
}

func TestRoutingStateIsolation(t *testing.T) {
	compiled := compileRoutingTestGraph(t, newTestGraph(t))

	first := newRoutingState(compiled)
	second := newRoutingState(compiled)

	_, err := first.resolveOutgoing(
		context.Background(),
		compiled,
		"A",
		NodeSucceeded,
		10,
	)
	if err != nil {
		t.Fatal(err)
	}

	edge := Edge{From: "A", To: "C"}

	if first.edges[edge] != edgeActive {
		t.Fatal("unexpected first edge status")
	}

	if second.edges[edge] != edgePending {
		t.Fatal("routing state leaked across runs")
	}

	if second.remaining["C"] != 1 {
		t.Fatal("remaining degrees were modified")
	}
}
