package runtime

import (
	"errors"
	"fmt"

	"hino/framework/graph"
	"hino/framework/runnable"
)

var ErrNilDAGTaskFactory = errors.New(
	"DAG task factory is nil",
)

type DAGTaskFactory func(
	task DAGTask,
) (runnable.Runnable[graph.NodeInput, any], error)

func compileDAGPlan(
	plan DAGPlan,
	factory DAGTaskFactory,
) (*graph.CompiledGraph, error) {
	if err := plan.Validate(); err != nil {
		return nil, err
	}

	if factory == nil {
		return nil, ErrNilDAGTaskFactory
	}

	g := graph.NewGraph()

	// 第一阶段：创建所有任务节点。
	for _, task := range plan.Tasks {
		component, err := factory(task)
		if err != nil {
			return nil, fmt.Errorf(
				"create DAG task %q: %w",
				task.ID,
				err,
			)
		}

		node, err := graph.NewNode(
			task.ID,
			component,
		)
		if err != nil {
			return nil, fmt.Errorf(
				"create DAG node %q: %w",
				task.ID,
				err,
			)
		}

		if err := g.AddNode(node); err != nil {
			return nil, err
		}
	}

	// 第二阶段：注册所有依赖关系。
	for _, task := range plan.Tasks {
		for _, dependency := range task.DependsOn {
			// 前置任务 -> 后续任务
			if err := g.AddEdge(
				dependency,
				task.ID,
			); err != nil {
				return nil, fmt.Errorf(
					"add DAG dependency %q -> %q: %w",
					dependency,
					task.ID,
					err,
				)
			}
		}
	}

	// 第三阶段：编译 Graph，检测循环依赖。
	compiled, err := g.Compile()
	if err != nil {
		return nil, fmt.Errorf(
			"compile DAG plan: %w",
			err,
		)
	}

	return compiled, nil
}
