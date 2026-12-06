package graph

import (
	"errors"
	"fmt"
	"sort"
)

var (
	ErrDuplicateNode = errors.New("duplicate node")
	ErrNodeNotFound  = errors.New("node not found")
	ErrDuplicateEdge = errors.New("duplicate edge")
	ErrSelfLoop      = errors.New("self loop is not allowed")
	ErrNilCondition  = errors.New("edge condition is nil")
)

type Graph struct {
	nodes           map[string]Node
	edges           map[Edge]struct{}
	conditions      map[Edge]EdgeCondition
	dependencyTypes map[Edge]DependencyType
}

func NewGraph() *Graph {
	return &Graph{
		nodes:           make(map[string]Node),
		edges:           make(map[Edge]struct{}),
		conditions:      make(map[Edge]EdgeCondition),
		dependencyTypes: make(map[Edge]DependencyType),
	}
}

func (g *Graph) AddNode(node Node) error {
	if err := node.Validate(); err != nil {
		return err
	}

	if _, exists := g.nodes[node.ID]; exists {
		return fmt.Errorf(
			"%w: %q",
			ErrDuplicateNode,
			node.ID,
		)
	}

	if g.nodes == nil {
		g.nodes = make(map[string]Node)
	}

	g.nodes[node.ID] = node

	return nil
}

func (g *Graph) AddEdge(from, to string) error {
	if _, exists := g.nodes[from]; !exists {
		return fmt.Errorf(
			"%w: %q",
			ErrNodeNotFound,
			from,
		)
	}

	if _, exists := g.nodes[to]; !exists {
		return fmt.Errorf(
			"%w: %q",
			ErrNodeNotFound,
			to,
		)
	}

	if from == to {
		return fmt.Errorf(
			"%w: %q",
			ErrSelfLoop,
			from,
		)
	}

	edge := Edge{
		From: from,
		To:   to,
	}

	if _, exists := g.edges[edge]; exists {
		return fmt.Errorf(
			"%w: %s -> %s",
			ErrDuplicateEdge,
			from,
			to,
		)
	}

	if g.edges == nil {
		g.edges = make(map[Edge]struct{})
	}

	g.edges[edge] = struct{}{}

	return nil
}

func (g *Graph) AddConditionalEdge(
	from string,
	to string,
	condition EdgeCondition,
) error {
	if condition == nil {
		return ErrNilCondition
	}

	// 复用普通边的节点校验、重复校验及自环校验。
	if err := g.AddEdge(from, to); err != nil {
		return err
	}

	if g.conditions == nil {
		g.conditions = make(map[Edge]EdgeCondition)
	}

	g.conditions[Edge{
		From: from,
		To:   to,
	}] = condition

	return nil
}

func (g *Graph) GetNode(id string) (Node, bool) {
	node, exists := g.nodes[id]

	return node, exists
}

func (g *Graph) Nodes() []Node {
	nodes := make([]Node, 0, len(g.nodes))

	for _, node := range g.nodes {
		nodes = append(nodes, node)
	}

	sort.Slice(nodes, func(i, j int) bool {
		return nodes[i].ID < nodes[j].ID
	})

	return nodes
}

func (g *Graph) Edges() []Edge {
	edges := make([]Edge, 0, len(g.edges))

	for edge := range g.edges {
		edges = append(edges, edge)
	}

	sort.Slice(edges, func(i, j int) bool {
		if edges[i].From != edges[j].From {
			return edges[i].From < edges[j].From
		}

		return edges[i].To < edges[j].To
	})

	return edges
}

func (g *Graph) Dependencies(id string) []string {
	dependencies := make([]string, 0)

	for edge := range g.edges {
		if edge.To == id {
			dependencies = append(
				dependencies,
				edge.From,
			)
		}
	}

	sort.Strings(dependencies)

	return dependencies
}

func (g *Graph) Children(id string) []string {
	children := make([]string, 0)

	for edge := range g.edges {
		if edge.From == id {
			children = append(children, edge.To)
		}
	}

	sort.Strings(children)

	return children
}

func (g *Graph) AddWeakEdge(from, to string) error {
	if err := g.AddEdge(from, to); err != nil {
		return err
	}

	if g.dependencyTypes == nil {
		g.dependencyTypes = make(map[Edge]DependencyType)
	}

	g.dependencyTypes[Edge{
		From: from,
		To:   to,
	}] = DependencyWeak

	return nil
}
