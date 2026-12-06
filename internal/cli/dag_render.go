package cli

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"hino/harness/runtime"
)

func renderDAGResult(
	stdout io.Writer,
	stderr io.Writer,
	result runtime.DAGRunResult,
	runErr error,
) error {
	// 无论运行成功还是失败，都展示 DAG 执行记录。
	dagErr := renderDAGDetails(stderr, result)

	// 复用原有统计及最终答案输出逻辑。
	return renderResult(
		stdout,
		stderr,
		result.RunResult,
		errors.Join(runErr, dagErr),
	)
}

func renderDAGDetails(
	writer io.Writer,
	result runtime.DAGRunResult,
) error {
	if len(result.Plan.Tasks) == 0 {
		return nil
	}

	var output strings.Builder

	fmt.Fprintln(&output, "\n========== DAG Plan ==========")

	for _, task := range result.Plan.Tasks {
		dependencies := strings.Join(
			task.DependsOn,
			", ",
		)

		if dependencies == "" {
			dependencies = "(none)"
		}

		fmt.Fprintf(
			&output,
			"\nTask: %s\nGoal: %s\nDepends on: %s\n",
			task.ID,
			task.Goal,
			dependencies,
		)
	}

	fmt.Fprintln(&output, "\n========== DAG Execution ==========")

	for _, task := range result.Plan.Tasks {
		state, exists :=
			result.GraphResult.NodeStates[task.ID]

		if !exists {
			// 例如 DAG 编译失败，节点尚未进入调度阶段。
			fmt.Fprintf(
				&output,
				"\nTask: %s\nStatus: not scheduled\n",
				task.ID,
			)

			continue
		}

		fmt.Fprintf(
			&output,
			"\nTask: %s\nStatus: %s\nDuration: %s\n",
			task.ID,
			state.Status,
			state.Duration(),
		)

		if state.Err != nil {
			fmt.Fprintf(
				&output,
				"Error: %v\n",
				state.Err,
			)
		}

		taskResult, exists := result.Tasks[task.ID]

		if exists {
			fmt.Fprintf(
				&output,
				"Answer: %s\n",
				taskResult.Answer,
			)
		}
	}

	if len(result.GraphResult.ExecutionOrder) > 0 {
		fmt.Fprintf(
			&output,
			"\nExecution order: %s\n",
			strings.Join(
				result.GraphResult.ExecutionOrder,
				" -> ",
			),
		)
	}

	if len(result.Verifications) > 0 {
		fmt.Fprintln(
			&output,
			"\n========== Verification ==========",
		)

		for i, verification := range result.Verifications {
			fmt.Fprintf(
				&output,
				"Verification %d: passed=%t\nFeedback: %s\n",
				i+1,
				verification.Passed,
				verification.Feedback,
			)
		}
	}

	_, err := io.WriteString(
		writer,
		output.String(),
	)

	return err
}
