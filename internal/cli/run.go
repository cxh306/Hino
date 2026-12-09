package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"hino/applications/coding"
	"hino/components/tool"
	"hino/harness/runtime"
)

const usage = `Usage:
  hino run [options] <prompt>
  hino run --checkpoint-file <path> --resume [options]
  hino run --help
  hino chat [options]
  hino eval [options]
  hino memory put --dir <path> --key <keyword> <note>
  hino memory search --dir <path> <query>
  hino memory delete --dir <path> --key <keyword>
`

func Run(
	ctx context.Context,
	args []string,
	stdout io.Writer,
	stderr io.Writer,
) error {
	return runWithApproval(ctx, args, stdout, stderr, newTerminalApprover())
}

func runWithApproval(ctx context.Context, args []string, stdout, stderr io.Writer, approve tool.ApprovalFunc) error {
	if len(args) == 0 {
		return errors.New(usage)
	}

	switch args[0] {
	case "-h", "--help", "help":
		_, err := fmt.Fprint(stdout, usage)
		return err

	case "eval":
		return runEval(ctx, args[1:], stdout, stderr)

	case "memory":
		return runMemory(ctx, args[1:], stdout, stderr)

	case "chat":
		return runChat(ctx, args[1:], os.Stdin, stdout, stderr, approve)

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

	ctx, cancel := context.WithTimeout(ctx, config.Timeout)
	defer cancel()

	agent, err := buildAgent(ctx, config, approve)
	if err != nil {
		return err
	}

	runID := fmt.Sprintf(
		"run_%d",
		time.Now().UnixNano(),
	)

	if config.CheckpointFile != "" {
		return runCheckpoint(ctx, agent, config, runID, stdout, stderr)
	}

	if config.WorkspaceRoot != "" && config.Mode == ModeReAct {
		service, err := coding.NewService(agent, config.RequireGoTest)
		if err != nil {
			return err
		}
		request := coding.Request{RunID: runID, Goal: config.Prompt}
		if config.Stream {
			request.OnEvent = newStreamRenderer(stderr).Render
		}
		result, runErr := service.Run(ctx, request)
		return renderCodingResult(stdout, stderr, result, runErr)
	}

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

	case config.Mode == ModeDAG && !config.Stream:
		dagResult, err := agent.RunDAG(
			ctx,
			runID,
			config.Prompt,
		)

		return renderDAGResult(
			stdout,
			stderr,
			dagResult,
			err,
		)

	case config.Mode == ModeDAG && config.Stream:
		events, results := agent.RunDAGStream(
			ctx,
			runID,
			config.Prompt,
		)

		dagResult, err := consumeStream(
			events,
			results,
			stderr,
			cancel,
		)

		return renderDAGResult(
			stdout,
			stderr,
			dagResult,
			err,
		)

	default:
		return fmt.Errorf(
			"unsupported mode: %s",
			config.Mode,
		)
	}

	return renderResult(
		stdout,
		stderr,
		result,
		runErr,
	)
}

// consumeStream 统一消费三种 Streaming Run。
func consumeStream[T any](
	events <-chan runtime.AgentEvent,
	results <-chan runtime.StreamResult[T],
	writer io.Writer,
	cancel context.CancelFunc,
) (T, error) {
	var renderErr error

	renderer := newStreamRenderer(writer)

	for event := range events {
		if renderErr != nil {
			// 输出失败后继续排空 Channel，
			// 等待 Runtime 正常退出。
			continue
		}

		if err := renderer.Render(event); err != nil {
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
