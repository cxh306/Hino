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
		NodeState{
			ID:     "A",
			Status: NodeSucceeded,
		},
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

func TestRoutingInspectDependencies(t *testing.T) {
	g := NewGraph()

	addTestNodes(t, g, "A", "B", "C")

	addTestConditionalEdge(t, g, "A", "C", alwaysActive)
	addTestConditionalEdge(t, g, "B", "C", alwaysInactive)

	compiled := compileRoutingTestGraph(t, g)

	state := newRoutingState(compiled)

	ctx := context.Background()

	ready, err := state.resolveOutgoing(
		ctx,
		compiled,
		NodeState{
			ID:     "A",
			Status: NodeSucceeded,
		},
		10,
	)
	if err != nil {
		t.Fatal(err)
	}

	if len(ready) != 0 {
		t.Fatal("C should wait for B")
	}

	_, err = state.inspectDependencies(compiled, "C")

	if !errors.Is(err, ErrDependencyNotReady) {
		t.Fatalf("unexpected error: %v", err)
	}

	ready, err = state.resolveOutgoing(
		ctx,
		compiled,
		NodeState{
			ID:     "B",
			Status: NodeSucceeded,
		},
		20,
	)
	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(ready, []string{"C"}) {
		t.Fatal("C should be ready")
	}

	decision, err := state.inspectDependencies(
		compiled,
		"C",
	)
	if err != nil {
		t.Fatal(err)
	}

	if !decision.ShouldExecute {
		t.Fatal("C should execute")
	}

	if !reflect.DeepEqual(
		decision.ActiveDependencies,
		[]string{"A"},
	) {
		t.Fatal("unexpected active dependencies")
	}

	if len(decision.BlockedDependencies) != 0 {
		t.Fatal("unexpected blocked dependencies")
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
		NodeState{
			ID:     "A",
			Status: NodeSkipped,
		},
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
		NodeState{
			ID:     "A",
			Status: NodeSucceeded,
		},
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
		ctx,
		compiled,
		NodeState{
			ID:     "A",
			Status: NodeSucceeded,
		},
		10,
	)
	if err != nil {
		t.Fatal(err)
	}

	_, err = state.resolveOutgoing(
		ctx,
		compiled,
		NodeState{
			ID:     "A",
			Status: NodeSucceeded,
		},
		10,
	)

	if !errors.Is(err, ErrEdgeAlreadyResolved) {
		t.Fatalf("unexpected error: %v", err)
	}

	if state.remaining["B"] != 0 {
		t.Fatal("edge was resolved twice")
	}
}

func TestRoutingInvalidNodeStatus(t *testing.T) {
	compiled := compileRoutingTestGraph(
		t,
		newTestGraph(t),
	)

	state := newRoutingState(compiled)

	// NodeFailed 已经是合法的路由状态。
	for _, status := range []NodeStatus{
		NodePending,
		NodeRunning,
		NodeCanceled,
		NodeStatus("unknown"),
	} {
		_, err := state.resolveOutgoing(
			context.Background(),
			compiled,
			NodeState{
				ID:     "A",
				Status: status,
			},
			nil,
		)

		if !errors.Is(err, ErrInvalidRoutingStatus) {
			t.Fatalf(
				"status=%s unexpected error: %v",
				status,
				err,
			)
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
		NodeState{
			ID:     "A",
			Status: NodeSucceeded,
		},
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

func TestRoutingFailureResolution(t *testing.T) {
	tests := []struct {
		name       string
		status     NodeStatus
		nodeErr    error
		wantStrong edgeStatus
		wantWeak   edgeStatus
	}{
		{
			name:       "succeeded",
			status:     NodeSucceeded,
			wantStrong: edgeActive,
			wantWeak:   edgeActive,
		},
		{
			name:       "normal skip",
			status:     NodeSkipped,
			wantStrong: edgeInactive,
			wantWeak:   edgeInactive,
		},
		{
			name:       "failed",
			status:     NodeFailed,
			nodeErr:    errors.New("node failed"),
			wantStrong: edgeBlocked,
			wantWeak:   edgeDegraded,
		},
		{
			name:       "dependency failed",
			status:     NodeSkipped,
			nodeErr:    ErrDependencyFailed,
			wantStrong: edgeBlocked,
			wantWeak:   edgeDegraded,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := NewGraph()

			addTestNodes(t, g, "A", "B", "C")

			addTestEdges(
				t, g,
				Edge{From: "A", To: "B"},
			)

			addTestWeakEdge(t, g, "A", "C")

			compiled := compileRoutingTestGraph(t, g)

			routing := newRoutingState(compiled)

			ready, err := routing.resolveOutgoing(
				context.Background(),
				compiled,
				NodeState{
					ID:     "A",
					Status: tt.status,
					Err:    tt.nodeErr,
				},
				"A",
			)
			if err != nil {
				t.Fatal(err)
			}

			if !reflect.DeepEqual(
				ready,
				[]string{"B", "C"},
			) {
				t.Fatalf("unexpected ready nodes: %v", ready)
			}

			strong := Edge{From: "A", To: "B"}
			weak := Edge{From: "A", To: "C"}

			if routing.edges[strong] != tt.wantStrong {
				t.Fatal("incorrect strong edge status")
			}

			if routing.edges[weak] != tt.wantWeak {
				t.Fatal("incorrect weak edge status")
			}

			if routing.remaining["B"] != 0 ||
				routing.remaining["C"] != 0 {
				t.Fatal("dependencies were not resolved")
			}
		})
	}
}

func TestRoutingDependencyDecision(t *testing.T) {
	tests := []struct {
		name       string
		statuses   []edgeStatus
		execute    bool
		wantActive []string
		wantBlock  []string
	}{
		{
			name:       "root",
			execute:    true,
			wantActive: []string{},
			wantBlock:  []string{},
		},
		{
			name:       "all active",
			statuses:   []edgeStatus{edgeActive, edgeActive},
			execute:    true,
			wantActive: []string{"A", "B"},
			wantBlock:  []string{},
		},
		{
			name:       "active and inactive",
			statuses:   []edgeStatus{edgeActive, edgeInactive},
			execute:    true,
			wantActive: []string{"A"},
			wantBlock:  []string{},
		},
		{
			name:       "active and degraded",
			statuses:   []edgeStatus{edgeActive, edgeDegraded},
			execute:    true,
			wantActive: []string{"A"},
			wantBlock:  []string{},
		},
		{
			name:       "all degraded",
			statuses:   []edgeStatus{edgeDegraded, edgeDegraded},
			execute:    true,
			wantActive: []string{},
			wantBlock:  []string{},
		},
		{
			name:       "active and blocked",
			statuses:   []edgeStatus{edgeActive, edgeBlocked},
			execute:    false,
			wantActive: []string{"A"},
			wantBlock:  []string{"B"},
		},
		{
			name:       "blocked and degraded",
			statuses:   []edgeStatus{edgeBlocked, edgeDegraded},
			execute:    false,
			wantActive: []string{},
			wantBlock:  []string{"A"},
		},
		{
			name:       "all inactive",
			statuses:   []edgeStatus{edgeInactive, edgeInactive},
			execute:    false,
			wantActive: []string{},
			wantBlock:  []string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := NewGraph()

			addTestNodes(t, g, "C")

			ids := []string{"A", "B"}

			for i := range tt.statuses {
				id := ids[i]

				addTestNodes(t, g, id)

				addTestEdges(
					t, g,
					Edge{From: id, To: "C"},
				)
			}

			compiled := compileRoutingTestGraph(t, g)

			routing := newRoutingState(compiled)

			// 直接构造路由状态，验证依赖判断规则。
			for i, status := range tt.statuses {
				routing.edges[Edge{
					From: ids[i],
					To:   "C",
				}] = status
			}

			routing.remaining["C"] = 0

			decision, err := routing.inspectDependencies(
				compiled,
				"C",
			)
			if err != nil {
				t.Fatal(err)
			}

			if decision.ShouldExecute != tt.execute {
				t.Fatal("unexpected execution decision")
			}

			if !reflect.DeepEqual(
				decision.ActiveDependencies,
				tt.wantActive,
			) {
				t.Fatal("unexpected active dependencies")
			}

			if !reflect.DeepEqual(
				decision.BlockedDependencies,
				tt.wantBlock,
			) {
				t.Fatal("unexpected blocked dependencies")
			}

			skipErr := decision.skipError("C")

			if len(tt.wantBlock) > 0 {
				if !errors.Is(skipErr, ErrDependencyFailed) {
					t.Fatal("missing dependency failure error")
				}
			} else if skipErr != nil {
				t.Fatal("unexpected skip error")
			}
		})
	}
}

func TestRoutingConditionPanicAtomic(t *testing.T) {
	g := NewGraph()

	addTestNodes(t, g, "A", "B", "C")

	addTestConditionalEdge(
		t, g, "A", "B", alwaysActive,
	)

	addTestConditionalEdge(
		t, g, "A", "C",
		func(ctx context.Context, output any) (bool, error) {
			panic("unexpected panic")
		},
	)

	compiled := compileRoutingTestGraph(t, g)

	routing := newRoutingState(compiled)

	_, err := routing.resolveOutgoing(
		context.Background(),
		compiled,
		NodeState{
			ID:     "A",
			Status: NodeSucceeded,
		},
		10,
	)

	if !errors.Is(err, ErrConditionPanic) ||
		!errors.Is(err, ErrConditionEvaluation) {
		t.Fatalf("unexpected error: %v", err)
	}

	for _, status := range routing.edges {
		if status != edgePending {
			t.Fatal("routing state was partially committed")
		}
	}

	if routing.remaining["B"] != 1 ||
		routing.remaining["C"] != 1 {
		t.Fatal("remaining in-degrees were modified")
	}
}
