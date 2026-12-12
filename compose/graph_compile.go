package compose

import (
	"context"
	"fmt"
	"reflect"
)

type compiledNode struct {
	key  string
	node *graphNode
}

type compiledGraph[I, O any] struct {
	steps []compiledNode
}

func validateEdge(
	from, to string,
	outputType, inputType reflect.Type,
) error {
	if !outputType.AssignableTo(inputType) {
		return fmt.Errorf(
			"edge %q -> %q: output type %v "+
				"is not assignable to input type %v",
			from,
			to,
			outputType,
			inputType,
		)
	}

	return nil
}

func (g *Graph[I, O]) compile() (
	*compiledGraph[I, O],
	error,
) {
	result := &compiledGraph[I, O]{
		steps: make(
			[]compiledNode,
			0,
			len(g.nodes),
		),
	}

	visited := make(
		map[string]bool,
		len(g.nodes),
	)

	current := START
	currentOutputType := reflect.TypeFor[I]()

	for {
		next, exists := g.edges[current]

		if !exists {
			return nil, fmt.Errorf(
				"node %q has no successor",
				current,
			)
		}

		// END 是虚拟节点，
		// 它的输入类型就是 Graph 的输出类型。
		if next == END {
			err := validateEdge(
				current,
				END,
				currentOutputType,
				reflect.TypeFor[O](),
			)

			if err != nil {
				return nil, err
			}

			break
		}

		// 本节尚不支持循环执行。
		if visited[next] {
			return nil, fmt.Errorf(
				"cycle detected at node %q",
				next,
			)
		}

		node, exists := g.nodes[next]

		if !exists {
			return nil, fmt.Errorf(
				"node %q does not exist",
				next,
			)
		}

		// 校验前驱输出和当前节点输入。
		err := validateEdge(
			current,
			next,
			currentOutputType,
			node.inputType(),
		)

		if err != nil {
			return nil, err
		}

		result.steps = append(
			result.steps,
			compiledNode{
				key:  next,
				node: node,
			},
		)

		visited[next] = true

		current = next
		currentOutputType = node.outputType()
	}

	// 确保不存在孤立或不可达的节点。
	if len(visited) != len(g.nodes) {
		return nil, fmt.Errorf(
			"graph contains %d unreachable nodes",
			len(g.nodes)-len(visited),
		)
	}

	return result, nil
}

func (g *Graph[I, O]) Compile(
	ctx context.Context,
) (Runnable[I, O], error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	compiled, err := g.compile()
	if err != nil {
		return nil, err
	}

	return newRunnablePacker[I, O, Option](
		compiled.run,
		nil,
		nil,
		nil,
		false,
	), nil
}
