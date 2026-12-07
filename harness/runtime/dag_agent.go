package runtime

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"hino/framework/graph"
	"hino/framework/runnable"
	"hino/schema"
)

const dagMaxConcurrent = 2

var ErrDAGVerificationFailed = errors.New(
	"DAG answer verification failed",
)

type DAGRunResult struct {
	RunResult

	Plan          DAGPlan
	Tasks         map[string]DAGTaskResult
	GraphResult   graph.GraphResult
	Verifications []Verification
}

func (a *Agent) RunDAG(
	ctx context.Context,
	runID string,
	goal string,
) (DAGRunResult, error) {
	return a.runDAGWithEmitter(
		ctx,
		runID,
		goal,
		nil,
	)
}

func (a *Agent) runDAGWithEmitter(
	ctx context.Context,
	runID string,
	goal string,
	emitter *eventEmitter,
) (result DAGRunResult, runErr error) {
	if strings.TrimSpace(goal) == "" {
		return result, errors.New("DAG goal is empty")
	}

	history := []schema.Message{
		schema.SystemMessage(a.config.SystemPrompt),
		schema.UserMessage(goal),
	}

	state, err := NewRunState(
		runID,
		history,
		a.config.Budget,
	)
	if err != nil {
		return result, err
	}

	state.emitter = emitter

	if err := state.Start(); err != nil {
		return result, err
	}

	if err := a.initRunArtifacts(state); err != nil {
		return result, err
	}

	defer func() {
		runErr = finishDAGState(
			ctx,
			state,
			result.Answer,
			runErr,
		)

		result.RunResult = state.Snapshot()
	}()

	if err := state.emit(
		ctx,
		AgentEvent{
			Type:   EventRunStarted,
			Status: RunRunning,
		},
	); err != nil {
		return result, err
	}

	if err := a.loadRunMemory(ctx, state, goal); err != nil {
		return result, err
	}
	return a.runDAG(ctx, state, goal)
}

func (a *Agent) runDAG(
	ctx context.Context,
	state *RunState,
	goal string,
) (DAGRunResult, error) {
	result := DAGRunResult{
		Tasks: make(map[string]DAGTaskResult),
	}

	toolInfos := a.runToolInfos(state)

	// 同一次 DAG Run 中所有子任务共享 Tool Gate。
	state.toolGate = newToolGate(toolInfos)

	// ============================
	// 1. DAG Planning
	// ============================

	plan, err := a.createDAGPlan(
		ctx,
		state,
		goal,
		toolInfos,
	)
	if err != nil {
		return result, err
	}

	result.Plan = plan

	// ============================
	// 2. 创建子任务执行记录
	// ============================

	taskRuns := make([]RunResult, len(plan.Tasks))

	taskIndices := make(
		map[string]int,
		len(plan.Tasks),
	)

	for i, task := range plan.Tasks {
		taskIndices[task.ID] = i
	}

	// ============================
	// 3. 创建 Task Factory
	// ============================

	factory := func(
		task DAGTask,
	) (runnable.Runnable[graph.NodeInput, any], error) {
		index := taskIndices[task.ID]

		component := runnable.RunnableFunc[graph.NodeInput, any](
			func(
				ctx context.Context,
				input graph.NodeInput,
			) (any, error) {
				child, err := a.newDAGTaskState(
					state,
					task,
					input,
				)
				if err != nil {
					return nil, err
				}

				// 不同 Worker 仅写入自己的 Slice 元素。
				// Graph 完成前，父任务不会读取该 Slice。
				defer func() {
					taskRuns[index] = child.Snapshot()
				}()

				return a.executeDAGTask(
					ctx,
					child,
					task,
					toolInfos,
				)
			},
		)

		return component, nil
	}

	// ============================
	// 4. Graph Compile
	// ============================

	compiled, err := compileDAGPlan(
		plan,
		factory,
	)
	if err != nil {
		return result, err
	}

	executor, err := graph.NewExecutor(compiled)
	if err != nil {
		return result, err
	}

	// ============================
	// 5. Graph Execute
	// ============================

	graphResult, graphErr := executor.ExecuteConcurrent(
		ctx,
		graph.SchedulerConfig{
			MaxConcurrent: dagMaxConcurrent,
		},
	)

	result.GraphResult = graphResult

	// ============================
	// 6. Merge Task Runs
	// ============================

	// 无论 Graph 成功还是失败，都必须先合并执行记录。
	mergeDAGTaskRuns(
		state,
		taskRuns,
	)

	completed := make(
		[]PlanStepResult,
		0,
		len(plan.Tasks),
	)

	// 按拓扑顺序汇总成功的任务结果。
	for _, id := range compiled.TopologicalOrder() {
		output, exists := graphResult.Outputs[id]
		if !exists {
			continue
		}

		taskResult, ok := output.(DAGTaskResult)
		if !ok {
			return result, errors.Join(
				graphErr,
				fmt.Errorf(
					"%w: task=%q output type=%T",
					ErrInvalidDAGTaskInput,
					id,
					output,
				),
			)
		}

		result.Tasks[id] = taskResult

		completed = append(
			completed,
			PlanStepResult{
				Step:   taskResult.Goal,
				Answer: taskResult.Answer,
			},
		)
	}

	if graphErr != nil {
		return result, fmt.Errorf(
			"execute DAG: %w",
			graphErr,
		)
	}

	if err := ctx.Err(); err != nil {
		return result, err
	}

	// ============================
	// 7. Synthesis
	// ============================

	answer, err := a.synthesize(
		ctx,
		state,
		goal,
		completed,
	)
	if err != nil {
		return result, err
	}

	// ============================
	// 8. Verification
	// ============================

	verification, err := a.verify(
		ctx,
		state,
		goal,
		answer,
	)
	if err != nil {
		return result, err
	}

	result.Verifications = append(
		result.Verifications,
		verification,
	)

	if !verification.Passed {
		return result, fmt.Errorf(
			"%w: %s",
			ErrDAGVerificationFailed,
			verification.Feedback,
		)
	}

	if err := ctx.Err(); err != nil {
		return result, err
	}

	if err := state.AppendMessages(
		schema.AssistantMessage(answer),
	); err != nil {
		return result, err
	}

	result.Answer = answer

	return result, nil
}

// finishDAGState 完成父任务或子任务的状态。
func finishDAGState(
	ctx context.Context,
	state *RunState,
	answer string,
	runErr error,
) error {
	status := RunSucceeded

	switch {
	case ctx.Err() != nil:
		status = RunCanceled
		runErr = errors.Join(runErr, ctx.Err())

	case errors.Is(runErr, ErrBudgetExceeded):
		status = RunBudgetExceeded

	case runErr != nil:
		status = RunFailed
	}

	if status != RunSucceeded {
		answer = ""
	}

	finishErr := state.Finish(
		status,
		answer,
		runErr,
	)

	return errors.Join(runErr, finishErr)
}
