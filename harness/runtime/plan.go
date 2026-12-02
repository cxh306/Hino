package runtime

import (
	"fmt"
	"strings"
)

const maxPlanSteps = 8

type Plan struct {
	Tasks []string `json:"tasks" jsonschema:"required"`
}

func (p Plan) Validate() error {
	if len(p.Tasks) == 0 ||
		len(p.Tasks) > maxPlanSteps {
		return fmt.Errorf(
			"%w: expected 1 to %d steps",
			ErrInvalidPlan,
			maxPlanSteps,
		)
	}

	for i, step := range p.Tasks {
		if strings.TrimSpace(step) == "" {
			return fmt.Errorf(
				"%w: empty step at index %d",
				ErrInvalidPlan,
				i,
			)
		}
	}

	return nil
}

type TaskResult struct {
	Task   string `json:"task"`
	Answer string `json:"answer"`
}

type PlannedRunResult struct {
	RunResult

	Plan      Plan
	Completed []TaskResult
}
