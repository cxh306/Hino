package runtime

import (
	"context"
	"fmt"
	"strings"

	"hino/components/structured"
	"hino/schema"
)

const plannerPrompt = `
Plan the work needed to satisfy the user's goal. Return JSON in the supplied schema, with 1 to 8 executable steps. Write them in the language of the original goal.

- Default to one step. Keep the checks for a single outcome together even when they require several tool calls. For a service startup diagnosis, one step can read the requested configuration and log, check the configured port, and record the evidence.
- Split only when the user needs distinct outcomes that cannot be investigated together. Include each requested check once and plan with the listed tools.
- Leave final analysis, synthesis and verification to the runtime.
`

const replanInstructions = `
Use verification feedback to plan only what remains unresolved. Check earlier reports against tool results when available.
- Reuse successful checks. Repeat a check only to correct a failure, resolve conflicting evidence or obtain an explicitly needed fresh observation.
- If an earlier action may have changed state, check its outcome before retrying.
- If only the interpretation needs correction, request one step that reassesses existing evidence without new tool calls. When a check is unavailable, use the step to identify the limitation instead of repeating the same attempt.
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
	if phase == PhaseReplan {
		systemPrompt.WriteString(replanInstructions)
	}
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
