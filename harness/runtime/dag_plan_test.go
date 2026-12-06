package runtime

import (
	"errors"
	"fmt"
	"testing"
)

func newTestDAGPlan() DAGPlan {
	return DAGPlan{
		Tasks: []DAGTask{
			{
				ID:        "read_config",
				Goal:      "读取配置文件",
				DependsOn: []string{},
			},
			{
				ID:        "read_log",
				Goal:      "读取日志文件",
				DependsOn: []string{},
			},
			{
				ID:        "check_port",
				Goal:      "检查端口占用",
				DependsOn: []string{"read_config"},
			},
			{
				ID:   "diagnosis",
				Goal: "综合故障诊断",
				DependsOn: []string{
					"check_port",
					"read_log",
				},
			},
		},
	}
}

func TestDAGPlanValidate(t *testing.T) {
	plan := newTestDAGPlan()

	if err := plan.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestDAGPlanInvalid(t *testing.T) {
	tests := []struct {
		name   string
		modify func(*DAGPlan)
	}{
		{
			name: "empty plan",
			modify: func(plan *DAGPlan) {
				plan.Tasks = nil
			},
		},
		{
			name: "too many tasks",
			modify: func(plan *DAGPlan) {
				plan.Tasks = make(
					[]DAGTask,
					maxDAGTasks+1,
				)

				for i := range plan.Tasks {
					plan.Tasks[i] = DAGTask{
						ID:   fmt.Sprintf("task_%d", i),
						Goal: "execute task",
					}
				}
			},
		},
		{
			name: "empty ID",
			modify: func(plan *DAGPlan) {
				plan.Tasks[0].ID = ""
			},
		},
		{
			name: "whitespace ID",
			modify: func(plan *DAGPlan) {
				plan.Tasks[0].ID = " "
			},
		},
		{
			name: "ID with surrounding whitespace",
			modify: func(plan *DAGPlan) {
				plan.Tasks[0].ID = " read_config "
			},
		},
		{
			name: "duplicate ID",
			modify: func(plan *DAGPlan) {
				plan.Tasks[1].ID = plan.Tasks[0].ID
			},
		},
		{
			name: "empty goal",
			modify: func(plan *DAGPlan) {
				plan.Tasks[0].Goal = ""
			},
		},
		{
			name: "whitespace goal",
			modify: func(plan *DAGPlan) {
				plan.Tasks[0].Goal = "  "
			},
		},
		{
			name: "unknown dependency",
			modify: func(plan *DAGPlan) {
				plan.Tasks[2].DependsOn = []string{
					"unknown_task",
				}
			},
		},
		{
			name: "self dependency",
			modify: func(plan *DAGPlan) {
				plan.Tasks[2].DependsOn = []string{
					"check_port",
				}
			},
		},
		{
			name: "duplicate dependency",
			modify: func(plan *DAGPlan) {
				plan.Tasks[2].DependsOn = []string{
					"read_config",
					"read_config",
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			plan := newTestDAGPlan()

			tt.modify(&plan)

			err := plan.Validate()

			if !errors.Is(err, ErrInvalidDAGPlan) {
				t.Fatalf(
					"want ErrInvalidDAGPlan, got %v",
					err,
				)
			}
		})
	}
}

func TestDAGPlanForwardReference(t *testing.T) {
	plan := DAGPlan{
		Tasks: []DAGTask{
			{
				ID:        "B",
				Goal:      "execute B",
				DependsOn: []string{"A"},
			},
			{
				ID:        "A",
				Goal:      "execute A",
				DependsOn: []string{},
			},
		},
	}

	if err := plan.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestDAGPlanSingleTask(t *testing.T) {
	plan := DAGPlan{
		Tasks: []DAGTask{
			{
				ID:        "A",
				Goal:      "execute A",
				DependsOn: []string{},
			},
		},
	}

	if err := plan.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestDAGPlanMaxTasks(t *testing.T) {
	plan := DAGPlan{
		Tasks: make([]DAGTask, maxDAGTasks),
	}

	for i := range plan.Tasks {
		plan.Tasks[i] = DAGTask{
			ID:        fmt.Sprintf("task_%d", i),
			Goal:      "execute task",
			DependsOn: []string{},
		}
	}

	if err := plan.Validate(); err != nil {
		t.Fatal(err)
	}
}

// Validate 只验证任务结构及依赖引用。
// 循环依赖交给 Graph.Compile() 处理。
func TestDAGPlanCycleValidationBoundary(t *testing.T) {
	plan := DAGPlan{
		Tasks: []DAGTask{
			{
				ID:        "A",
				Goal:      "execute A",
				DependsOn: []string{"B"},
			},
			{
				ID:        "B",
				Goal:      "execute B",
				DependsOn: []string{"A"},
			},
		},
	}

	if err := plan.Validate(); err != nil {
		t.Fatalf(
			"structural validation should pass: %v",
			err,
		)
	}
}
