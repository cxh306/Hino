package graph

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"hino/framework/runnable"
)

func TestGraphCompile(t *testing.T) {
	g := newTestGraph(t)

	compiled, err := g.Compile()
	if err != nil {
		t.Fatal(err)
	}

	if compiled == nil {
		t.Fatal("expected compiled graph")
	}

	if len(compiled.Nodes()) != 4 {
		t.Fatal("expected four nodes")
	}

	expected := []string{"A", "B", "C", "D"}

	if !reflect.DeepEqual(
		compiled.TopologicalOrder(),
		expected,
	) {
		t.Fatalf(
			"want %v, got %v",
			expected,
			compiled.TopologicalOrder(),
		)
	}

	node, exists := compiled.GetNode("A")
	if !exists {
		t.Fatal("expected node A")
	}

	if node.ID != "A" || node.Component == nil {
		t.Fatal("invalid compiled node")
	}

	if _, exists := compiled.GetNode("unknown"); exists {
		t.Fatal("unexpected node")
	}
}

func TestCompileEmptyGraph(t *testing.T) {
	g := NewGraph()

	compiled, err := g.Compile()

	if !errors.Is(err, ErrEmptyGraph) {
		t.Fatalf("want ErrEmptyGraph, got %v", err)
	}

	if compiled != nil {
		t.Fatal("expected nil compiled graph")
	}
}

func TestCompileSingleNode(t *testing.T) {
	g := NewGraph()

	addTestNodes(t, g, "A")

	compiled, err := g.Compile()
	if err != nil {
		t.Fatal(err)
	}

	expected := []string{"A"}

	if !reflect.DeepEqual(
		compiled.TopologicalOrder(),
		expected,
	) {
		t.Fatal("unexpected topological order")
	}

	if compiled.InDegrees()["A"] != 0 {
		t.Fatal("expected zero in-degree")
	}

	if len(compiled.Dependencies("A")) != 0 {
		t.Fatal("unexpected dependencies")
	}

	if len(compiled.Children("A")) != 0 {
		t.Fatal("unexpected children")
	}
}

func TestCompileCycle(t *testing.T) {
	g := NewGraph()

	addTestNodes(t, g, "A", "B", "C")

	addTestEdges(
		t,
		g,
		Edge{From: "A", To: "B"},
		Edge{From: "B", To: "C"},
		Edge{From: "C", To: "A"},
	)

	compiled, err := g.Compile()

	if !errors.Is(err, ErrCycleDetected) {
		t.Fatalf("want ErrCycleDetected, got %v", err)
	}

	if compiled != nil {
		t.Fatal("expected nil compiled graph")
	}
}

func TestCompilePartialCycle(t *testing.T) {
	g := NewGraph()

	addTestNodes(t, g, "A", "B", "C", "D", "E")

	// A -> B
	//
	// C -> D -> E
	//      ^    |
	//      |____|
	addTestEdges(
		t,
		g,
		Edge{From: "A", To: "B"},
		Edge{From: "C", To: "D"},
		Edge{From: "D", To: "E"},
		Edge{From: "E", To: "D"},
	)

	compiled, err := g.Compile()

	if !errors.Is(err, ErrCycleDetected) {
		t.Fatalf("want ErrCycleDetected, got %v", err)
	}

	if compiled != nil {
		t.Fatal("expected nil compiled graph")
	}
}

func TestCompileDiamondGraph(t *testing.T) {
	g := NewGraph()

	addTestNodes(t, g, "A", "B", "C", "D")

	//     A
	//    / \
	//   B   C
	//    \ /
	//     D
	addTestEdges(
		t,
		g,
		Edge{From: "A", To: "B"},
		Edge{From: "A", To: "C"},
		Edge{From: "B", To: "D"},
		Edge{From: "C", To: "D"},
	)

	compiled, err := g.Compile()
	if err != nil {
		t.Fatal(err)
	}

	expected := []string{"A", "B", "C", "D"}

	if !reflect.DeepEqual(
		compiled.TopologicalOrder(),
		expected,
	) {
		t.Fatalf(
			"want %v, got %v",
			expected,
			compiled.TopologicalOrder(),
		)
	}

	assertValidTopologicalOrder(t, g, compiled)
}

func TestCompileDisconnectedGraph(t *testing.T) {
	g := NewGraph()

	addTestNodes(t, g, "A", "B", "C", "D", "E")

	// A -> B
	// C -> D
	// E
	addTestEdges(
		t,
		g,
		Edge{From: "A", To: "B"},
		Edge{From: "C", To: "D"},
	)

	compiled, err := g.Compile()
	if err != nil {
		t.Fatal(err)
	}

	expected := []string{"A", "C", "E", "B", "D"}

	if !reflect.DeepEqual(
		compiled.TopologicalOrder(),
		expected,
	) {
		t.Fatalf(
			"want %v, got %v",
			expected,
			compiled.TopologicalOrder(),
		)
	}

	assertValidTopologicalOrder(t, g, compiled)
}

func TestCompileDependencies(t *testing.T) {
	g := newTestGraph(t)

	compiled, err := g.Compile()
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		id   string
		want []string
	}{
		{"A", []string{}},
		{"B", []string{}},
		{"C", []string{"A"}},
		{"D", []string{"B", "C"}},
		{"unknown", []string{}},
	}

	for _, tt := range tests {
		t.Run(tt.id, func(t *testing.T) {
			actual := compiled.Dependencies(tt.id)

			if !reflect.DeepEqual(actual, tt.want) {
				t.Fatalf(
					"want %v, got %v",
					tt.want,
					actual,
				)
			}
		})
	}
}

func TestCompileChildren(t *testing.T) {
	g := newTestGraph(t)

	compiled, err := g.Compile()
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		id   string
		want []string
	}{
		{"A", []string{"C"}},
		{"B", []string{"D"}},
		{"C", []string{"D"}},
		{"D", []string{}},
		{"unknown", []string{}},
	}

	for _, tt := range tests {
		t.Run(tt.id, func(t *testing.T) {
			actual := compiled.Children(tt.id)

			if !reflect.DeepEqual(actual, tt.want) {
				t.Fatalf(
					"want %v, got %v",
					tt.want,
					actual,
				)
			}
		})
	}
}

func TestCompileInDegrees(t *testing.T) {
	g := newTestGraph(t)

	compiled, err := g.Compile()
	if err != nil {
		t.Fatal(err)
	}

	expected := map[string]int{
		"A": 0,
		"B": 0,
		"C": 1,
		"D": 2,
	}

	actual := compiled.InDegrees()

	if !reflect.DeepEqual(actual, expected) {
		t.Fatalf("want %v, got %v", expected, actual)
	}

	// 修改返回的入度表，不应影响编译结果。
	actual["A"] = 100
	actual["D"] = 0

	delete(actual, "B")

	if !reflect.DeepEqual(
		compiled.InDegrees(),
		expected,
	) {
		t.Fatal("original in-degrees were modified")
	}
}

func TestTopologicalSortPreservesInDegrees(t *testing.T) {
	children := map[string][]string{
		"A": {"C"},
		"B": {"D"},
		"C": {"D"},
		"D": {},
	}

	inDegrees := map[string]int{
		"A": 0,
		"B": 0,
		"C": 1,
		"D": 2,
	}

	expectedDegrees := map[string]int{
		"A": 0,
		"B": 0,
		"C": 1,
		"D": 2,
	}

	for i := 0; i < 10; i++ {
		order, err := topologicalSort(
			children,
			inDegrees,
		)
		if err != nil {
			t.Fatal(err)
		}

		expectedOrder := []string{"A", "B", "C", "D"}

		if !reflect.DeepEqual(order, expectedOrder) {
			t.Fatalf("unexpected order: %v", order)
		}

		if !reflect.DeepEqual(
			inDegrees,
			expectedDegrees,
		) {
			t.Fatal("topological sort modified in-degrees")
		}
	}
}

func TestCompileDeterministic(t *testing.T) {
	g := newTestGraph(t)

	expected := []string{"A", "B", "C", "D"}

	for i := 0; i < 100; i++ {
		compiled, err := g.Compile()
		if err != nil {
			t.Fatal(err)
		}

		if !reflect.DeepEqual(
			compiled.TopologicalOrder(),
			expected,
		) {
			t.Fatalf(
				"unexpected order: %v",
				compiled.TopologicalOrder(),
			)
		}
	}
}

func TestCompileDeterministicInsertionOrder(t *testing.T) {
	first := NewGraph()

	addTestNodes(t, first, "A", "B", "C", "D")

	addTestEdges(
		t,
		first,
		Edge{From: "A", To: "C"},
		Edge{From: "B", To: "D"},
		Edge{From: "C", To: "D"},
	)

	second := NewGraph()

	addTestNodes(t, second, "D", "C", "B", "A")

	addTestEdges(
		t,
		second,
		Edge{From: "C", To: "D"},
		Edge{From: "B", To: "D"},
		Edge{From: "A", To: "C"},
	)

	firstCompiled, err := first.Compile()
	if err != nil {
		t.Fatal(err)
	}

	secondCompiled, err := second.Compile()
	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(
		firstCompiled.TopologicalOrder(),
		secondCompiled.TopologicalOrder(),
	) {
		t.Fatal("insertion order affected compilation")
	}

	if !reflect.DeepEqual(
		firstCompiled.InDegrees(),
		secondCompiled.InDegrees(),
	) {
		t.Fatal("insertion order affected in-degrees")
	}
}

func TestCompileIsolation(t *testing.T) {
	g := newTestGraph(t)

	compiled, err := g.Compile()
	if err != nil {
		t.Fatal(err)
	}

	// 修改原始 Graph。
	addTestNodes(t, g, "E")

	addTestEdges(
		t,
		g,
		Edge{From: "D", To: "E"},
	)

	if len(compiled.Nodes()) != 4 {
		t.Fatal("compiled graph was modified")
	}

	if _, exists := compiled.GetNode("E"); exists {
		t.Fatal("new node leaked into compiled graph")
	}

	if len(compiled.Children("D")) != 0 {
		t.Fatal("new edge leaked into compiled graph")
	}

	expected := []string{"A", "B", "C", "D"}

	if !reflect.DeepEqual(
		compiled.TopologicalOrder(),
		expected,
	) {
		t.Fatal("compiled order was modified")
	}

	// 重新编译时，应使用最新的 Graph。
	recompiled, err := g.Compile()
	if err != nil {
		t.Fatal(err)
	}

	if len(recompiled.Nodes()) != 5 {
		t.Fatal("recompiled graph should contain five nodes")
	}

	expected = []string{"A", "B", "C", "D", "E"}

	if !reflect.DeepEqual(
		recompiled.TopologicalOrder(),
		expected,
	) {
		t.Fatalf(
			"unexpected recompiled order: %v",
			recompiled.TopologicalOrder(),
		)
	}
}

func TestCompileAccessorIsolation(t *testing.T) {
	g := newTestGraph(t)

	compiled, err := g.Compile()
	if err != nil {
		t.Fatal(err)
	}

	nodes := compiled.Nodes()
	order := compiled.TopologicalOrder()
	children := compiled.Children("A")
	dependencies := compiled.Dependencies("D")

	nodes[0].ID = "modified"
	nodes[0].Component = nil

	order[0] = "modified"
	children[0] = "modified"
	dependencies[0] = "modified"

	node, exists := compiled.GetNode("A")

	if !exists || node.ID != "A" || node.Component == nil {
		t.Fatal("compiled node was modified")
	}

	if !reflect.DeepEqual(
		compiled.TopologicalOrder(),
		[]string{"A", "B", "C", "D"},
	) {
		t.Fatal("compiled order was modified")
	}

	if !reflect.DeepEqual(
		compiled.Children("A"),
		[]string{"C"},
	) {
		t.Fatal("compiled children were modified")
	}

	if !reflect.DeepEqual(
		compiled.Dependencies("D"),
		[]string{"B", "C"},
	) {
		t.Fatal("compiled dependencies were modified")
	}
}

func TestCompileDoesNotExecute(t *testing.T) {
	g := NewGraph()

	calls := 0

	component := runnable.RunnableFunc[NodeInput, any](
		func(
			ctx context.Context,
			input NodeInput,
		) (any, error) {
			calls++
			return "OK", nil
		},
	)

	for _, id := range []string{"A", "B", "C"} {
		node, err := NewNode(id, component)
		if err != nil {
			t.Fatal(err)
		}

		if err := g.AddNode(node); err != nil {
			t.Fatal(err)
		}
	}

	addTestEdges(
		t,
		g,
		Edge{From: "A", To: "B"},
		Edge{From: "B", To: "C"},
	)

	compiled, err := g.Compile()
	if err != nil {
		t.Fatal(err)
	}

	compiled.Nodes()
	compiled.Children("A")
	compiled.Dependencies("B")
	compiled.TopologicalOrder()
	compiled.InDegrees()

	if calls != 0 {
		t.Fatalf("want zero calls, got %d", calls)
	}
}

func TestCompileFIFOOrder(t *testing.T) {
	g := NewGraph()

	addTestNodes(t, g, "A", "B", "C", "Z")

	// A -> B -> C
	// Z 是独立节点。
	addTestEdges(
		t,
		g,
		Edge{From: "A", To: "B"},
		Edge{From: "B", To: "C"},
	)

	compiled, err := g.Compile()
	if err != nil {
		t.Fatal(err)
	}

	// 初始队列：[A, Z]
	// 处理 A：[Z, B]
	// 处理 Z：[B]
	// 处理 B：[C]
	//
	// FIFO 不保证全局字典序最小。
	expected := []string{"A", "Z", "B", "C"}

	if !reflect.DeepEqual(
		compiled.TopologicalOrder(),
		expected,
	) {
		t.Fatalf(
			"want %v, got %v",
			expected,
			compiled.TopologicalOrder(),
		)
	}

	assertValidTopologicalOrder(t, g, compiled)
}

// 验证每个节点只出现一次，并且所有上游节点
// 均位于对应下游节点之前。
func assertValidTopologicalOrder(
	t *testing.T,
	g *Graph,
	compiled *CompiledGraph,
) {
	t.Helper()

	order := compiled.TopologicalOrder()

	if len(order) != len(g.Nodes()) {
		t.Fatal("topological order has incorrect length")
	}

	positions := make(map[string]int, len(order))

	for index, id := range order {
		if _, exists := positions[id]; exists {
			t.Fatalf("duplicate node in order: %s", id)
		}

		if _, exists := g.GetNode(id); !exists {
			t.Fatalf("unknown node in order: %s", id)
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
				"invalid dependency order: %s -> %s",
				edge.From,
				edge.To,
			)
		}
	}
}
