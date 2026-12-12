package compose

import (
	"context"
	"fmt"
	"maps"
	"reflect"
)

type compiledGraph[I, O any] struct {
	nodes    map[string]*graphNode
	edges    map[string]string
	branches map[string]*GraphBranch

	maxRunSteps int

	state *localStateSpec
}

func validateStateHandler(
	nodeKey string,
	phase string,
	handler *stateHandler,
	dataType reflect.Type,
	state *localStateSpec,
) error {
	if handler == nil {
		return nil
	}

	if state == nil {
		return fmt.Errorf(
			"node %q %s handler requires local state",
			nodeKey,
			phase,
		)
	}

	if handler.stateType != state.stateType {
		return fmt.Errorf(
			"node %q %s handler state type mismatch: "+
				"expected %v, got %v",
			nodeKey,
			phase,
			state.stateType,
			handler.stateType,
		)
	}

	if handler.dataType != dataType {
		return fmt.Errorf(
			"node %q %s handler data type mismatch: "+
				"expected %v, got %v",
			nodeKey,
			phase,
			dataType,
			handler.dataType,
		)
	}

	return nil
}

func validateEdge(
	from, to string,
	outputType, inputType reflect.Type,
) error {
	if !outputType.AssignableTo(inputType) {
		return fmt.Errorf(
			"edge %q -> %q: type %v is not assignable to %v",
			from,
			to,
			outputType,
			inputType,
		)
	}

	// 当前类型擦除实现使用类型断言，
	// 尚不支持不同具体类型间的隐式赋值适配。
	if outputType != inputType &&
		inputType.Kind() != reflect.Interface {
		return fmt.Errorf(
			"edge %q -> %q: concrete type adaptation "+
				"from %v to %v is not supported",
			from,
			to,
			outputType,
			inputType,
		)
	}

	return nil
}

func reachableFrom(
	start string,
	adjacency map[string][]string,
) map[string]bool {
	visited := map[string]bool{
		start: true,
	}

	queue := []string{start}

	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]

		for _, next := range adjacency[current] {
			if visited[next] {
				continue
			}

			visited[next] = true
			queue = append(queue, next)
		}
	}

	return visited
}

func (g *Graph[I, O]) compile(
	maxRunSteps int,
) (*compiledGraph[I, O], error) {
	for key, node := range g.nodes {
		if err := validateStateHandler(
			key,
			"pre",
			node.preHandler,
			node.inputType(),
			g.state,
		); err != nil {
			return nil, err
		}

		if err := validateStateHandler(
			key,
			"post",
			node.postHandler,
			node.outputType(),
			g.state,
		); err != nil {
			return nil, err
		}
	}
	adjacency := make(map[string][]string)
	reverse := make(map[string][]string)

	// START 也参与后继规则及类型校验。
	sources := make(
		[]string,
		0,
		len(g.nodes)+1,
	)

	sources = append(sources, START)

	for key := range g.nodes {
		sources = append(sources, key)
	}

	for _, from := range sources {
		var outputType reflect.Type

		if from == START {
			outputType = reflect.TypeFor[I]()
		} else {
			outputType = g.nodes[from].outputType()
		}

		var targets []string

		if branch, exists := g.branches[from]; exists {
			// 上游输出必须能够作为 Branch 输入。
			if err := validateEdge(
				from,
				from+".branch",
				outputType,
				branch.inputType,
			); err != nil {
				return nil, err
			}

			for target := range branch.endNodes {
				targets = append(targets, target)
			}
		} else if next, exists := g.edges[from]; exists {
			targets = []string{next}
		} else {
			return nil, fmt.Errorf(
				"node %q has no successor",
				from,
			)
		}

		// 校验所有可能的后继节点。
		for _, to := range targets {
			var inputType reflect.Type

			if to == END {
				inputType = reflect.TypeFor[O]()
			} else {
				node, exists := g.nodes[to]

				if !exists {
					return nil, fmt.Errorf(
						"target node %q does not exist",
						to,
					)
				}

				inputType = node.inputType()
			}

			if err := validateEdge(
				from,
				to,
				outputType,
				inputType,
			); err != nil {
				return nil, err
			}

			adjacency[from] = append(
				adjacency[from],
				to,
			)

			reverse[to] = append(
				reverse[to],
				from,
			)
		}
	}

	// 检查 START 是否可以到达所有节点。
	reachable := reachableFrom(
		START,
		adjacency,
	)

	if !reachable[END] {
		return nil, fmt.Errorf(
			"END is not reachable from START",
		)
	}

	for key := range g.nodes {
		if !reachable[key] {
			return nil, fmt.Errorf(
				"node %q is unreachable from START",
				key,
			)
		}
	}

	// 反向遍历：检查所有节点是否存在退出路径。
	canReachEnd := reachableFrom(
		END,
		reverse,
	)

	for key := range g.nodes {
		if !canReachEnd[key] {
			return nil, fmt.Errorf(
				"node %q has no path to END",
				key,
			)
		}
	}

	return &compiledGraph[I, O]{
		nodes:       maps.Clone(g.nodes),
		edges:       maps.Clone(g.edges),
		branches:    maps.Clone(g.branches),
		maxRunSteps: maxRunSteps,

		state: g.state,
	}, nil
}

func (g *Graph[I, O]) Compile(
	ctx context.Context,
	opts ...GraphCompileOption,
) (Runnable[I, O], error) {
	options := graphCompileOptions{
		maxRunSteps: defaultMaxRunSteps,
	}

	for _, opt := range opts {
		if opt == nil {
			return nil, fmt.Errorf(
				"compile option must not be nil",
			)
		}

		opt(&options)
	}

	if options.maxRunSteps <= 0 {
		return nil, fmt.Errorf(
			"max run steps must be positive",
		)
	}

	compiled, err := g.compile(
		options.maxRunSteps,
	)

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
