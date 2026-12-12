package compose

import (
	"fmt"

	"hino/components/model"
)

const (
	START = "start"
	END   = "end"
)

type Graph[I, O any] struct {
	nodes    map[string]*graphNode
	edges    map[string]string
	branches map[string]*GraphBranch

	state *localStateSpec
}

func NewGraph[I, O any](
	opts ...GraphOption,
) *Graph[I, O] {
	options := &graphOptions{}

	for _, opt := range opts {
		if opt == nil {
			panic("graph option must not be nil")
		}

		opt(options)
	}

	return &Graph[I, O]{
		nodes:    make(map[string]*graphNode),
		edges:    make(map[string]string),
		branches: make(map[string]*GraphBranch),

		state: options.state,
	}
}

func (g *Graph[I, O]) AddLambdaNode(
	key string,
	lambda *Lambda,
	opts ...GraphAddNodeOpt,
) error {
	node, err := newLambdaNode(lambda)

	if err != nil {
		return err
	}

	return g.addNode(key, node, opts...)
}

func (g *Graph[I, O]) AddChatModelNode(
	key string,
	chatModel model.BaseChatModel,
	opts ...GraphAddNodeOpt,
) error {
	node, err := newChatModelNode(chatModel)

	if err != nil {
		return err
	}

	return g.addNode(key, node, opts...)
}

func (g *Graph[I, O]) AddToolsNode(
	key string,
	toolsNode *ToolsNode,
	opts ...GraphAddNodeOpt,
) error {
	node, err := newToolsNode(toolsNode)

	if err != nil {
		return err
	}

	return g.addNode(key, node, opts...)
}

func (g *Graph[I, O]) addNode(
	key string,
	node *graphNode,
	opts ...GraphAddNodeOpt,
) error {
	if key == "" {
		return fmt.Errorf(
			"node key must not be empty",
		)
	}

	if key == START || key == END {
		return fmt.Errorf(
			"node key %q is reserved",
			key,
		)
	}

	if node == nil || node.cr == nil {
		return fmt.Errorf(
			"node %q has no executor",
			key,
		)
	}

	if _, exists := g.nodes[key]; exists {
		return fmt.Errorf(
			"node %q already exists",
			key,
		)
	}

	for _, opt := range opts {
		if opt == nil {
			return fmt.Errorf(
				"node %q has nil option",
				key,
			)
		}

		opt(node)
	}

	g.nodes[key] = node

	return nil
}

func (g *Graph[I, O]) AddEdge(
	from, to string,
) error {
	if from == END {
		return fmt.Errorf(
			"END cannot be an edge source",
		)
	}

	if to == START {
		return fmt.Errorf(
			"START cannot be an edge target",
		)
	}

	if from != START {
		if _, exists := g.nodes[from]; !exists {
			return fmt.Errorf(
				"source node %q does not exist",
				from,
			)
		}
	}

	if to != END {
		if _, exists := g.nodes[to]; !exists {
			return fmt.Errorf(
				"target node %q does not exist",
				to,
			)
		}
	}

	if _, exists := g.branches[from]; exists {
		return fmt.Errorf(
			"node %q already has a branch",
			from,
		)
	}

	if next, exists := g.edges[from]; exists {
		return fmt.Errorf(
			"node %q already has successor %q",
			from,
			next,
		)
	}

	g.edges[from] = to

	return nil
}

func (g *Graph[I, O]) AddBranch(
	from string,
	branch *GraphBranch,
) error {
	if from == END {
		return fmt.Errorf(
			"END cannot be a branch source",
		)
	}

	if from != START {
		if _, exists := g.nodes[from]; !exists {
			return fmt.Errorf(
				"source node %q does not exist",
				from,
			)
		}
	}

	if branch == nil ||
		branch.invoke == nil ||
		branch.inputType == nil {
		return fmt.Errorf(
			"branch is not initialized",
		)
	}

	if len(branch.endNodes) == 0 {
		return fmt.Errorf(
			"branch must have at least one target",
		)
	}

	if _, exists := g.edges[from]; exists {
		return fmt.Errorf(
			"node %q already has a fixed edge",
			from,
		)
	}

	if _, exists := g.branches[from]; exists {
		return fmt.Errorf(
			"node %q already has a branch",
			from,
		)
	}

	for target := range branch.endNodes {
		if target == START {
			return fmt.Errorf(
				"START cannot be a branch target",
			)
		}

		if target != END {
			if _, exists := g.nodes[target]; !exists {
				return fmt.Errorf(
					"target node %q does not exist",
					target,
				)
			}
		}
	}

	g.branches[from] = branch

	return nil
}
