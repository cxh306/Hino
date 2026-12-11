package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"hino/schema"
)

const maxReplans = 1

func (a *Agent) RunPlanned(
	ctx context.Context,
	runID string,
	goal string,
) (PlannedRunResult, error) {
	return a.runPlanned(ctx, runID, goal, nil)
}

func (a *Agent) runPlanned(
	ctx context.Context,
	runID string,
	goal string,
	emitter *eventEmitter,
) (PlannedRunResult, error) {
	var result PlannedRunResult

	state, err := a.startRun(runID, goal)
	if err != nil {
		return result, err
	}

	state.emitter = emitter

	finish := func(
		answer string,
		runErr error,
	) (PlannedRunResult, error) {
		result.RunResult, runErr = finishRun(
			ctx,
			state,
			answer,
			runErr,
		)

		return result, runErr
	}

	// 1. 发送 RunStarted。
	if err := state.emit(ctx, AgentEvent{
		Type:   EventRunStarted,
		Status: RunRunning,
	}); err != nil {
		return finish("", err)
	}
	toolInfos, err := a.registry.Infos(ctx)

	if err != nil {
		return finish("", err)
	}
	// 2. 生成初始计划。
	plan, err := a.createPlan(
		ctx,
		state,
		goal,
		toolInfos,
		PhasePlanning,
	)
	if err != nil {
		return finish("", err)
	}

	result.Plan = plan

	for attempt := 0; ; attempt++ {
		// 3. 执行计划。
		err := a.executePlan(
			ctx,
			state,
			goal,
			plan,
			&result.Completed,
			toolInfos,
		)
		if err != nil {
			return finish("", err)
		}

		// 4. 生成候选答案。
		answer, err := a.synthesize(
			ctx,
			state,
			goal,
			result.Completed,
		)
		if err != nil {
			return finish("", err)
		}

		// 5. 核验候选答案。
		verification, err := a.verify(
			ctx,
			state,
			goal,
			answer,
		)
		if err != nil {
			return finish("", err)
		}

		result.Verifications = append(
			result.Verifications,
			verification,
		)

		// 6. 核验通过。
		if verification.Passed {
			err := state.AppendMessages(
				schema.UserMessage(goal),
				schema.AssistantMessage(answer, nil),
			)
			if err != nil {
				return finish("", err)
			}

			return finish(answer, nil)
		}

		// 7. 检查重新规划次数。
		if attempt >= maxReplans {
			return finish(
				"",
				fmt.Errorf(
					"%w: %s",
					ErrVerificationFailed,
					verification.Feedback,
				),
			)
		}

		// 8. 生成补充计划。
		plan, err = a.createPlan(
			ctx,
			state,
			buildReplanPrompt(
				goal,
				result.Completed,
				verification.Feedback,
			),
			toolInfos,
			PhaseReplan,
		)
		if err != nil {
			return finish("", err)
		}

		result.Replans = append(
			result.Replans,
			plan,
		)
	}
}

// executePlan 按顺序执行当前计划中的所有子任务。
func (a *Agent) executePlan(
	ctx context.Context,
	state *RunState,
	goal string,
	plan Plan,
	completed *[]PlanStepResult,
	toolInfos []schema.ToolInfo,
) error {
	for _, step := range plan.Steps {
		prompt := buildStepPrompt(
			goal,
			step,
			*completed,
		)

		if err := state.AppendMessages(
			schema.UserMessage(prompt),
		); err != nil {
			return err
		}

		answer, err := a.runUntilStop(
			ctx,
			state,
			toolInfos,
			PhaseTask,
		)
		if err != nil {
			return err
		}

		*completed = append(
			*completed,
			PlanStepResult{
				Step:   step,
				Answer: answer,
			},
		)
	}

	return nil
}

func buildStepPrompt(
	goal string,
	step string,
	completed []PlanStepResult,
) string {
	return fmt.Sprintf(`
You are a subtask executor managed by a planning agent.
You are not a conversational assistant.

Overall goal (background only):
%s

Previous task reports:
%s

Current subtask:
%s

Rules:
- Execute only the current subtask.
- Reuse previous evidence when available.
- Do not repeat completed work unnecessarily.
- Do not execute other subtasks.
- Report only findings relevant to the current subtask.
- Base findings on actual evidence.
- Do not ask the user follow-up questions.
- Do not ask whether to continue.
- Do not propose unrelated next steps.
- Return a concise factual report.
- Use the language of the original user goal.
- Stop when the current subtask is complete.
`,
		goal,
		formatCompleted(completed),
		step,
	)
}

func formatCompleted(
	completed []PlanStepResult,
) string {
	if len(completed) == 0 {
		return "(none)"
	}

	var builder strings.Builder

	for i, item := range completed {
		fmt.Fprintf(
			&builder,
			"%d. Task: %q\n   Result: %q\n",
			i+1,
			item.Step,
			item.Answer,
		)
	}

	return builder.String()
}

// buildReplanPrompt 只构造补充规划所需要的上下文。
func buildReplanPrompt(
	goal string,
	completed []PlanStepResult,
	feedback string,
) string {
	return fmt.Sprintf(`
Original goal:
%s

Previous task reports:
%s

Verification feedback:
%s

Generate a supplementary plan.

Requirements:
- Address only unresolved requirements.
- Do not unnecessarily repeat successful tasks.
- Previous task reports may contain errors.
- Do not blindly retry operations with uncertain side effects.
`,
		goal,
		formatCompleted(completed),
		feedback,
	)
}

// synthesize 生成候选答案，不直接修改 History。
func (a *Agent) synthesize(
	ctx context.Context,
	state *RunState,
	goal string,
	completed []PlanStepResult,
) (string, error) {
	const systemPrompt = `
You are a result synthesis assistant.

Answer the original user goal using task reports
and actual tool evidence.

Requirements:
- Distinguish current observations from historical evidence.
- Do not claim causation beyond available evidence.
- Prefer safe and non-destructive recommendations.
- Answer the original goal directly.
- Do not ask unnecessary follow-up questions.
`

	input := struct {
		Goal      string           `json:"goal"`
		Completed []PlanStepResult `json:"completed"`
		Evidence  []ToolEvidence   `json:"evidence"`
	}{
		Goal:      goal,
		Completed: completed,
		Evidence:  collectEvidence(state.result.Steps),
	}

	data, err := json.Marshal(input)
	if err != nil {
		return "", err
	}

	request := a.newRequest(
		[]*schema.Message{
			schema.SystemMessage(systemPrompt),
			schema.UserMessage(string(data)),
		},
		nil,
	)

	message, _, err := a.executeTurn(
		ctx,
		state,
		request,
		false,
		PhaseSynthesis,
	)
	if err != nil {
		return "", err
	}

	return message.Content, nil
}
