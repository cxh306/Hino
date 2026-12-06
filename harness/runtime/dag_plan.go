package runtime

import (
	"errors"
	"fmt"
	"strings"
)

const maxDAGTasks = 8

var ErrInvalidDAGPlan = errors.New("invalid DAG plan")

type DAGTask struct {
	ID        string   `json:"id" jsonschema:"required"`
	Goal      string   `json:"goal" jsonschema:"required"`
	DependsOn []string `json:"depends_on" jsonschema:"required"`
}

type DAGPlan struct {
	Tasks []DAGTask `json:"tasks" jsonschema:"required"`
}

func (p DAGPlan) Validate() error {
	if len(p.Tasks) == 0 || len(p.Tasks) > maxDAGTasks {
		return fmt.Errorf(
			"%w: task count must be between 1 and %d",
			ErrInvalidDAGPlan,
			maxDAGTasks,
		)
	}

	ids := make(map[string]struct{}, len(p.Tasks))

	// 第一阶段：验证任务并建立 ID 集合。
	for _, task := range p.Tasks {
		if task.ID == "" ||
			strings.TrimSpace(task.ID) != task.ID {
			return fmt.Errorf(
				"%w: invalid task ID %q",
				ErrInvalidDAGPlan,
				task.ID,
			)
		}

		if strings.TrimSpace(task.Goal) == "" {
			return fmt.Errorf(
				"%w: task %q has empty goal",
				ErrInvalidDAGPlan,
				task.ID,
			)
		}

		if _, exists := ids[task.ID]; exists {
			return fmt.Errorf(
				"%w: duplicate task ID %q",
				ErrInvalidDAGPlan,
				task.ID,
			)
		}

		ids[task.ID] = struct{}{}
	}

	// 第二阶段：验证任务依赖关系。
	for _, task := range p.Tasks {
		seen := make(
			map[string]struct{},
			len(task.DependsOn),
		)

		for _, dependency := range task.DependsOn {
			if dependency == task.ID {
				return fmt.Errorf(
					"%w: task %q depends on itself",
					ErrInvalidDAGPlan,
					task.ID,
				)
			}

			if _, exists := ids[dependency]; !exists {
				return fmt.Errorf(
					"%w: task %q depends on unknown task %q",
					ErrInvalidDAGPlan,
					task.ID,
					dependency,
				)
			}

			if _, exists := seen[dependency]; exists {
				return fmt.Errorf(
					"%w: task %q has duplicate dependency %q",
					ErrInvalidDAGPlan,
					task.ID,
					dependency,
				)
			}

			seen[dependency] = struct{}{}
		}
	}

	// 循环依赖由 Graph.Compile() 负责检测。
	return nil
}
