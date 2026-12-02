package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"time"

	"hino/harness/runtime"
)

const usage = `Usage:
  hino run [options] <prompt>
  hino run --help
`

func Run(
	ctx context.Context,
	args []string,
	stdout io.Writer,
	stderr io.Writer,
) error {
	if len(args) == 0 {
		return errors.New(usage)
	}

	switch args[0] {
	case "-h", "--help", "help":
		_, err := fmt.Fprint(stdout, usage)
		return err

	case "run":
		// 继续执行。

	default:
		return fmt.Errorf(
			"unknown command: %s",
			args[0],
		)
	}

	config, err := parseConfig(args[1:], stderr)
	if errors.Is(err, flag.ErrHelp) {
		return nil
	}
	if err != nil {
		return err
	}

	agent, err := BuildAgent(config)
	if err != nil {
		return err
	}

	// 控制整个 Agent Run 的生命周期。
	ctx, cancel := context.WithTimeout(
		ctx,
		config.Timeout,
	)
	defer cancel()

	runID := fmt.Sprintf(
		"run_%d",
		time.Now().UnixNano(),
	)

	var result runtime.RunResult
	var runErr error

	switch {
	case config.Mode == ModeReAct && !config.Stream:
		result, runErr = agent.Run(
			ctx,
			runID,
			config.Prompt,
		)

	case config.Mode == ModeReAct && config.Stream:
		events, results := agent.RunStream(
			ctx,
			runID,
			config.Prompt,
		)

		result, runErr = consumeStream(
			events,
			results,
			stderr,
			cancel,
		)

	case config.Mode == ModePlanned && !config.Stream:
		planned, err := agent.RunPlanned(
			ctx,
			runID,
			config.Prompt,
		)

		result = planned.RunResult
		runErr = err

	case config.Mode == ModePlanned && config.Stream:
		events, results := agent.RunPlannedStream(
			ctx,
			runID,
			config.Prompt,
		)

		planned, err := consumeStream(
			events,
			results,
			stderr,
			cancel,
		)

		result = planned.RunResult
		runErr = err
	}

	return renderResult(
		stdout,
		stderr,
		result,
		runErr,
	)
}

// consumeStream 统一消费两种 Streaming Run。
func consumeStream[T any](
	events <-chan runtime.AgentEvent,
	results <-chan runtime.StreamResult[T],
	writer io.Writer,
	cancel context.CancelFunc,
) (T, error) {
	var renderErr error

	for event := range events {
		if renderErr != nil {
			// 输出失败后继续排空 Channel，
			// 等待 Runtime 正常退出。
			continue
		}

		if err := renderEvent(writer, event); err != nil {
			renderErr = err
			cancel()
		}
	}

	outcome, ok := <-results
	if !ok {
		var zero T

		return zero, errors.Join(
			renderErr,
			errors.New("missing stream result"),
		)
	}

	return outcome.Result, errors.Join(
		outcome.Err,
		renderErr,
	)
}
