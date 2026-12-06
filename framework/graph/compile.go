package graph

import (
	"errors"
	"maps"
	"slices"
	"sort"
)

var (
	ErrEmptyGraph    = errors.New("graph is empty")
	ErrCycleDetected = errors.New("graph contains a cycle")
)

type CompiledGraph struct {
	nodes           map[string]Node
	children        map[string][]string
	dependencies    map[string][]string
	inDegrees       map[string]int
	order           []string
	conditions      map[Edge]EdgeCondition
	dependencyTypes map[Edge]DependencyType
}

func (g *Graph) Compile() (*CompiledGraph, error) {
	if len(g.nodes) == 0 {
		return nil, ErrEmptyGraph
	}

	compiled := &CompiledGraph{
		nodes:           maps.Clone(g.nodes),
		children:        make(map[string][]string, len(g.nodes)),
		dependencies:    make(map[string][]string, len(g.nodes)),
		inDegrees:       make(map[string]int, len(g.nodes)),
		conditions:      maps.Clone(g.conditions),
		dependencyTypes: maps.Clone(g.dependencyTypes),
	}

	for id := range compiled.nodes {
		compiled.children[id] = []string{}
		compiled.dependencies[id] = []string{}
		compiled.inDegrees[id] = 0
	}

	for _, edge := range g.Edges() {
		compiled.children[edge.From] = append(
			compiled.children[edge.From],
			edge.To,
		)

		compiled.dependencies[edge.To] = append(
			compiled.dependencies[edge.To],
			edge.From,
		)

		compiled.inDegrees[edge.To]++
	}

	order, err := topologicalSort(
		compiled.children,
		compiled.inDegrees,
	)
	if err != nil {
		return nil, err
	}

	compiled.order = order

	return compiled, nil
}

// topologicalSort 使用 Kahn 算法进行拓扑排序。
//
// children 中的子节点已经按照字典序排列。
// inDegrees 是原始入度表，不允许直接修改。
func topologicalSort(
	children map[string][]string,
	inDegrees map[string]int,
) ([]string, error) {
	remaining := maps.Clone(inDegrees)

	queue := make([]string, 0, len(remaining))
	order := make([]string, 0, len(remaining))

	for id, degree := range remaining {
		if degree == 0 {
			queue = append(queue, id)
		}
	}

	sort.Strings(queue)

	for head := 0; head < len(queue); head++ {
		id := queue[head]

		order = append(order, id)

		for _, child := range children[id] {
			remaining[child]--

			if remaining[child] == 0 {
				queue = append(queue, child)
			}
		}
	}

	if len(order) != len(inDegrees) {
		return nil, ErrCycleDetected
	}

	return order, nil
}

func (g *CompiledGraph) GetNode(id string) (Node, bool) {
	node, exists := g.nodes[id]

	return node, exists
}

func (g *CompiledGraph) Nodes() []Node {
	nodes := make([]Node, 0, len(g.nodes))

	for _, node := range g.nodes {
		nodes = append(nodes, node)
	}

	sort.Slice(nodes, func(i, j int) bool {
		return nodes[i].ID < nodes[j].ID
	})

	return nodes
}

func (g *CompiledGraph) Dependencies(id string) []string {
	return append([]string{}, g.dependencies[id]...)
}

func (g *CompiledGraph) Children(id string) []string {
	return append([]string{}, g.children[id]...)
}

func (g *CompiledGraph) InDegrees() map[string]int {
	return maps.Clone(g.inDegrees)
}

func (g *CompiledGraph) TopologicalOrder() []string {
	return slices.Clone(g.order)
}
