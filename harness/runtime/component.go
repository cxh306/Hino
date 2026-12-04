package runtime

import (
	"context"

	"hino/framework/runnable"
)

type RunInput struct {
	RunID string
	Goal  string
}

func AdaptAgent(
	agent *Agent,
) runnable.Runnable[RunInput, RunResult] {
	return runnable.RunnableFunc[RunInput, RunResult](
		func(ctx context.Context, input RunInput) (RunResult, error) {
			return agent.Run(
				ctx,
				input.RunID,
				input.Goal,
			)
		},
	)
}

func AdaptPlannedAgent(
	agent *Agent,
) runnable.Runnable[RunInput, PlannedRunResult] {
	return runnable.RunnableFunc[RunInput, PlannedRunResult](
		func(ctx context.Context, input RunInput) (PlannedRunResult, error) {
			return agent.RunPlanned(
				ctx,
				input.RunID,
				input.Goal,
			)
		},
	)
}
