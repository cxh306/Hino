package graph

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"hino/framework/runnable"
)

func newTestNode(id string) Node {
	return Node{
		ID: id,
		Component: runnable.RunnableFunc[NodeInput, any](
			func(
				ctx context.Context,
				input NodeInput,
			) (any, error) {
				return id, nil
			},
		),
	}
}

func addTestNodes(
	t *testing.T,
	g *Graph,
	ids ...string,
) {
	t.Helper()

	for _, id := range ids {
		if err := g.AddNode(newTestNode(id)); err != nil {
			t.Fatal(err)
		}
	}
}

func addTestEdges(
	t *testing.T,
	g *Graph,
	edges ...Edge,
) {
	t.Helper()

	for _, edge := range edges {
		if err := g.AddEdge(edge.From, edge.To); err != nil {
			t.Fatal(err)
		}
	}
}

// 测试使用以下图结构：
//
// A -> C
// B -> D
// C -> D
func newTestGraph(t *testing.T) *Graph {
	t.Helper()

	g := NewGraph()

	addTestNodes(t, g, "D", "B", "A", "C")

	addTestEdges(
		t,
		g,
		Edge{From: "C", To: "D"},
		Edge{From: "B", To: "D"},
		Edge{From: "A", To: "C"},
	)

	return g
}

func TestNewNode(t *testing.T) {
	component := runnable.RunnableFunc[NodeInput, any](
		func(
			ctx context.Context,
			input NodeInput,
		) (any, error) {
			return "OK", nil
		},
	)

	node, err := NewNode("A", component)
	if err != nil {
		t.Fatal(err)
	}

	if node.ID != "A" {
		t.Fatalf("unexpected node ID: %q", node.ID)
	}

	result, err := node.Component.Invoke(
		context.Background(),
		NodeInput{},
	)
	if err != nil {
		t.Fatal(err)
	}

	if result != "OK" {
		t.Fatalf("unexpected result: %v", result)
	}
}

func TestNewNodeInvalid(t *testing.T) {
	component := newTestNode("A").Component

	tests := []struct {
		name      string
		id        string
		component runnable.Runnable[NodeInput, any]
		wantErr   error
	}{
		{
			name:      "empty ID",
			id:        "",
			component: component,
			wantErr:   ErrInvalidNodeID,
		},
		{
			name:      "blank ID",
			id:        "   ",
			component: component,
			wantErr:   ErrInvalidNodeID,
		},
		{
			name:      "leading whitespace",
			id:        " A",
			component: component,
			wantErr:   ErrInvalidNodeID,
		},
		{
			name:      "trailing whitespace",
			id:        "A ",
			component: component,
			wantErr:   ErrInvalidNodeID,
		},
		{
			name:      "nil component",
			id:        "A",
			component: nil,
			wantErr:   ErrNilComponent,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewNode(
				tt.id,
				tt.component,
			)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf(
					"want %v, got %v",
					tt.wantErr,
					err,
				)
			}
		})
	}
}

func TestGraphAddNode(t *testing.T) {
	g := NewGraph()

	node := newTestNode("A")

	if err := g.AddNode(node); err != nil {
		t.Fatal(err)
	}

	if len(g.Nodes()) != 1 {
		t.Fatal("expected one node")
	}

	actual, exists := g.GetNode("A")

	if !exists {
		t.Fatal("node A not found")
	}

	if actual.ID != "A" {
		t.Fatalf("unexpected node ID: %s", actual.ID)
	}

	if actual.Component == nil {
		t.Fatal("node component was lost")
	}

	if _, exists := g.GetNode("unknown"); exists {
		t.Fatal("unexpected node")
	}
}

func TestGraphDuplicateNode(t *testing.T) {
	g := NewGraph()

	addTestNodes(t, g, "A")

	replacement := Node{
		ID: "A",
		Component: runnable.RunnableFunc[NodeInput, any](
			func(
				ctx context.Context,
				input NodeInput,
			) (any, error) {
				return "replacement", nil
			},
		),
	}

	err := g.AddNode(replacement)

	if !errors.Is(err, ErrDuplicateNode) {
		t.Fatalf("want ErrDuplicateNode, got %v", err)
	}

	if len(g.Nodes()) != 1 {
		t.Fatal("duplicate node was added")
	}

	node, _ := g.GetNode("A")

	result, err := node.Component.Invoke(
		context.Background(),
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}

	if result != "A" {
		t.Fatal("original node was replaced")
	}
}

func TestGraphAddInvalidNode(t *testing.T) {
	g := NewGraph()

	err := g.AddNode(Node{
		ID:        "",
		Component: newTestNode("A").Component,
	})

	if !errors.Is(err, ErrInvalidNodeID) {
		t.Fatalf("unexpected error: %v", err)
	}

	err = g.AddNode(Node{
		ID:        "A",
		Component: nil,
	})

	if !errors.Is(err, ErrNilComponent) {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(g.Nodes()) != 0 {
		t.Fatal("invalid nodes were registered")
	}
}

func TestGraphAddEdge(t *testing.T) {
	g := NewGraph()

	addTestNodes(t, g, "A", "B")

	if err := g.AddEdge("A", "B"); err != nil {
		t.Fatal(err)
	}

	expected := []Edge{
		{From: "A", To: "B"},
	}

	if !reflect.DeepEqual(g.Edges(), expected) {
		t.Fatalf(
			"want %+v, got %+v",
			expected,
			g.Edges(),
		)
	}
}

func TestGraphDuplicateEdge(t *testing.T) {
	g := NewGraph()

	addTestNodes(t, g, "A", "B")

	addTestEdges(
		t,
		g,
		Edge{From: "A", To: "B"},
	)

	err := g.AddEdge("A", "B")

	if !errors.Is(err, ErrDuplicateEdge) {
		t.Fatalf("want ErrDuplicateEdge, got %v", err)
	}

	if len(g.Edges()) != 1 {
		t.Fatal("duplicate edge was added")
	}
}

func TestGraphMissingNode(t *testing.T) {
	g := NewGraph()

	addTestNodes(t, g, "A")

	tests := []Edge{
		{From: "unknown", To: "A"},
		{From: "A", To: "unknown"},
		{From: "unknown1", To: "unknown2"},
	}

	for _, edge := range tests {
		err := g.AddEdge(edge.From, edge.To)

		if !errors.Is(err, ErrNodeNotFound) {
			t.Fatalf(
				"want ErrNodeNotFound, got %v",
				err,
			)
		}
	}

	if len(g.Edges()) != 0 {
		t.Fatal("invalid edges were added")
	}
}

func TestGraphSelfLoop(t *testing.T) {
	g := NewGraph()

	addTestNodes(t, g, "A")

	err := g.AddEdge("A", "A")

	if !errors.Is(err, ErrSelfLoop) {
		t.Fatalf("want ErrSelfLoop, got %v", err)
	}

	if len(g.Edges()) != 0 {
		t.Fatal("self loop was added")
	}
}

func TestGraphDependencies(t *testing.T) {
	g := newTestGraph(t)

	tests := []struct {
		id   string
		want []string
	}{
		{
			id:   "A",
			want: []string{},
		},
		{
			id:   "B",
			want: []string{},
		},
		{
			id:   "C",
			want: []string{"A"},
		},
		{
			id:   "D",
			want: []string{"B", "C"},
		},
		{
			id:   "unknown",
			want: []string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.id, func(t *testing.T) {
			actual := g.Dependencies(tt.id)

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

func TestGraphChildren(t *testing.T) {
	g := newTestGraph(t)

	tests := []struct {
		id   string
		want []string
	}{
		{
			id:   "A",
			want: []string{"C"},
		},
		{
			id:   "B",
			want: []string{"D"},
		},
		{
			id:   "C",
			want: []string{"D"},
		},
		{
			id:   "D",
			want: []string{},
		},
		{
			id:   "unknown",
			want: []string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.id, func(t *testing.T) {
			actual := g.Children(tt.id)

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

func TestGraphDeterministicOrder(t *testing.T) {
	g := newTestGraph(t)

	addTestEdges(
		t,
		g,
		Edge{From: "A", To: "D"},
		Edge{From: "A", To: "B"},
	)

	expectedNodeIDs := []string{
		"A", "B", "C", "D",
	}

	expectedEdges := []Edge{
		{From: "A", To: "B"},
		{From: "A", To: "C"},
		{From: "A", To: "D"},
		{From: "B", To: "D"},
		{From: "C", To: "D"},
	}

	expectedChildren := []string{
		"B", "C", "D",
	}

	expectedDependencies := []string{
		"A", "B", "C",
	}

	for i := 0; i < 20; i++ {
		var nodeIDs []string

		for _, node := range g.Nodes() {
			nodeIDs = append(nodeIDs, node.ID)
		}

		if !reflect.DeepEqual(nodeIDs, expectedNodeIDs) {
			t.Fatalf(
				"unexpected node order: %v",
				nodeIDs,
			)
		}

		if !reflect.DeepEqual(g.Edges(), expectedEdges) {
			t.Fatalf(
				"unexpected edge order: %v",
				g.Edges(),
			)
		}

		if !reflect.DeepEqual(
			g.Children("A"),
			expectedChildren,
		) {
			t.Fatal("unexpected children order")
		}

		if !reflect.DeepEqual(
			g.Dependencies("D"),
			expectedDependencies,
		) {
			t.Fatal("unexpected dependencies order")
		}
	}
}

func TestGraphIsolation(t *testing.T) {
	g := newTestGraph(t)

	nodes := g.Nodes()
	edges := g.Edges()
	dependencies := g.Dependencies("D")
	children := g.Children("A")

	// 修改返回的集合。
	nodes[0].ID = "modified"
	nodes[0].Component = nil

	edges[0].From = "modified"
	edges[0].To = "modified"

	dependencies[0] = "modified"
	children[0] = "modified"

	// 验证内部节点不受影响。
	node, exists := g.GetNode("A")

	if !exists {
		t.Fatal("original node was removed")
	}

	if node.ID != "A" || node.Component == nil {
		t.Fatal("original node was modified")
	}

	expectedEdges := []Edge{
		{From: "A", To: "C"},
		{From: "B", To: "D"},
		{From: "C", To: "D"},
	}

	if !reflect.DeepEqual(g.Edges(), expectedEdges) {
		t.Fatal("original edges were modified")
	}

	if !reflect.DeepEqual(
		g.Dependencies("D"),
		[]string{"B", "C"},
	) {
		t.Fatal("original dependencies were modified")
	}

	if !reflect.DeepEqual(
		g.Children("A"),
		[]string{"C"},
	) {
		t.Fatal("original children were modified")
	}

	// GetNode 返回的也是 Node 值副本。
	node.ID = "modified"

	original, _ := g.GetNode("A")

	if original.ID != "A" {
		t.Fatal("GetNode result modified graph")
	}
}

func TestGraphAllowsCycleDuringBuild(t *testing.T) {
	g := NewGraph()

	addTestNodes(t, g, "A", "B", "C")

	addTestEdges(
		t,
		g,
		Edge{From: "A", To: "B"},
		Edge{From: "B", To: "C"},
		Edge{From: "C", To: "A"},
	)

	// 完整环检测由下一节 Graph Compile 负责。
	if len(g.Edges()) != 3 {
		t.Fatal("cycle should be allowed during build")
	}
}

func TestGraphBuildDoesNotExecuteNodes(t *testing.T) {
	g := NewGraph()

	calls := 0

	component := runnable.RunnableFunc[NodeInput, any](
		func(
			ctx context.Context,
			input NodeInput,
		) (any, error) {
			calls++
			return nil, nil
		},
	)

	for _, id := range []string{"A", "B"} {
		node, err := NewNode(id, component)
		if err != nil {
			t.Fatal(err)
		}

		if err := g.AddNode(node); err != nil {
			t.Fatal(err)
		}
	}

	if err := g.AddEdge("A", "B"); err != nil {
		t.Fatal(err)
	}

	g.Nodes()
	g.Edges()
	g.GetNode("A")
	g.Dependencies("B")
	g.Children("A")

	if calls != 0 {
		t.Fatalf(
			"want zero component calls, got %d",
			calls,
		)
	}
}

func TestGraphCaseSensitiveID(t *testing.T) {
	g := NewGraph()

	addTestNodes(t, g, "A", "a")

	if len(g.Nodes()) != 2 {
		t.Fatal("node IDs should be case-sensitive")
	}

	if err := g.AddEdge("A", "a"); err != nil {
		t.Fatal(err)
	}
}

func TestGraphEmpty(t *testing.T) {
	g := NewGraph()

	if len(g.Nodes()) != 0 {
		t.Fatal("expected empty nodes")
	}

	if len(g.Edges()) != 0 {
		t.Fatal("expected empty edges")
	}

	if len(g.Dependencies("A")) != 0 {
		t.Fatal("expected empty dependencies")
	}

	if len(g.Children("A")) != 0 {
		t.Fatal("expected empty children")
	}
}

func TestGraphZeroValue(t *testing.T) {
	var g Graph

	addTestNodes(t, &g, "A", "B")

	if err := g.AddEdge("A", "B"); err != nil {
		t.Fatal(err)
	}

	if len(g.Nodes()) != 2 {
		t.Fatal("expected two nodes")
	}

	if len(g.Edges()) != 1 {
		t.Fatal("expected one edge")
	}
}
