package runtime

import (
	"fmt"
	"strings"
)

const maxPlanSteps = 8

type Plan struct {
	Steps []string `json:"steps" jsonschema:"required"`
}

func (p Plan) Validate() error {
	if len(p.Steps) == 0 ||
		len(p.Steps) > maxPlanSteps {
		return fmt.Errorf(
			"%w: expected 1 to %d steps",
			ErrInvalidPlan,
			maxPlanSteps,
		)
	}

	for i, step := range p.Steps {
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

type PlanStepResult struct {
	Step   string `json:"step"`
	Answer string `json:"answer"`
}

type PlannedRunResult struct {
	RunResult
	Plan          Plan
	Completed     []PlanStepResult
	Replans       []Plan
	Verifications []Verification
}
