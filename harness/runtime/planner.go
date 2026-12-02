package runtime

import (
	"context"
	"fmt"
	"strings"

	"hino/components/structured"
	"hino/schema"
)

const plannerPrompt = `
You are a task planner.

Break the user's goal into 1 to 8 executable steps.

Requirements:
- Generate the minimum number of necessary subtasks.
- Each subtask must have a distinct objective.
- Avoid overlapping or redundant subtasks.
- Do not include final answer synthesis as a subtask.
- Final synthesis and verification are handled by the runtime.
`

func (a *Agent) createPlan(
	ctx context.Context,
	state *RunState,
	goal string,
	toolInfos []schema.ToolInfo,
	phase ModelPhase,
) (Plan, error) {
	var systemPrompt strings.Builder

	systemPrompt.WriteString(plannerPrompt)
	systemPrompt.WriteString("\nAvailable tools:\n")

	for _, info := range toolInfos {
		fmt.Fprintf(
			&systemPrompt,
			"- %s: %s\n",
			info.Name,
			info.Description,
		)
	}

	// Planner 使用独立的模型上下文，不提供可执行工具。
	request := a.newRequest(
		[]schema.Message{
			schema.SystemMessage(systemPrompt.String()),
			schema.UserMessage(goal),
		},
		nil,
	)

	planSchema, compiled, err := structured.GetSchema[Plan](
		a.schemaRegistry,
	)
	if err != nil {
		return Plan{}, err
	}

	request.ResponseFormat = &schema.ResponseFormat{
		Name:   "task_plan",
		Schema: planSchema,
		Strict: true,
	}

	message, _, err := a.executeTurn(
		ctx,
		state,
		request,
		false,
		phase,
	)
	if err != nil {
		return Plan{}, err
	}

	plan, err := structured.ParseOutput[Plan](
		message.Content,
		compiled,
	)
	if err != nil {
		return Plan{}, fmt.Errorf(
			"%w: %w",
			ErrInvalidPlan,
			err,
		)
	}

	if err := plan.Validate(); err != nil {
		return Plan{}, err
	}

	return plan, nil
}
