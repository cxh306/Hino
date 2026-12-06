package runtime

import (
	"context"
	"encoding/json"
	"fmt"

	"hino/components/structured"
	"hino/schema"
)

const dagPlanningSystemPrompt = `
你是一个任务规划器。

根据用户目标及可用工具，将任务拆分为具有依赖关系的有向无环任务图。

要求：
1. 每个任务具有唯一且明确的 ID。
2. 每个任务具有独立、明确、可执行的目标。
3. depends_on 表示必须先完成的任务 ID。
4. 独立任务之间不要添加不必要的依赖。
5. 根任务的 depends_on 为空数组。
6. 不允许循环依赖。
7. 任务数量必须在 1 到 8 之间。
8. 不要规划超出可用工具及执行能力的任务。
9. 只负责任务规划，不直接执行任务。
10. 按指定 JSON Schema 返回结果。
`

func (a *Agent) createDAGPlan(
	ctx context.Context,
	state *RunState,
	goal string,
	toolInfos []schema.ToolInfo,
) (DAGPlan, error) {
	rawSchema, compiledSchema, err :=
		structured.GetSchema[DAGPlan](
			a.schemaRegistry,
		)
	if err != nil {
		return DAGPlan{}, fmt.Errorf(
			"get DAG plan schema: %w",
			err,
		)
	}

	prompt, err := buildDAGPlanningPrompt(
		goal,
		toolInfos,
	)
	if err != nil {
		return DAGPlan{}, err
	}

	// 独立规划 History，不使用执行阶段的历史消息。
	history := []schema.Message{
		schema.SystemMessage(dagPlanningSystemPrompt),
		schema.UserMessage(prompt),
	}

	// Planner 不注册可调用工具。
	request := a.newRequest(history, nil)

	request.ResponseFormat = &schema.ResponseFormat{
		Name:   "dag_plan",
		Schema: rawSchema,
		Strict: true,
	}

	// 复用已有 Runtime 执行治理能力。
	message, _, err := a.executeTurn(
		ctx,
		state,
		request,
		false,
		PhasePlanning,
	)
	if err != nil {
		return DAGPlan{}, fmt.Errorf(
			"generate DAG plan: %w",
			err,
		)
	}

	plan, err := structured.ParseOutput[DAGPlan](
		message.Content,
		compiledSchema,
	)
	if err != nil {
		return DAGPlan{}, fmt.Errorf(
			"parse DAG plan: %w",
			err,
		)
	}

	if err := plan.Validate(); err != nil {
		return DAGPlan{}, err
	}

	return plan, nil
}

func buildDAGPlanningPrompt(
	goal string,
	toolInfos []schema.ToolInfo,
) (string, error) {
	if toolInfos == nil {
		toolInfos = []schema.ToolInfo{}
	}

	input := struct {
		Goal  string            `json:"goal"`
		Tools []schema.ToolInfo `json:"available_tools"`
	}{
		Goal:  goal,
		Tools: toolInfos,
	}

	data, err := json.MarshalIndent(
		input,
		"",
		"  ",
	)
	if err != nil {
		return "", fmt.Errorf(
			"encode DAG planning input: %w",
			err,
		)
	}

	return string(data), nil
}
