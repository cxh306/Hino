package cli

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"hino/applications/coding"
	"hino/harness/runtime"
)

func renderEvent(
	writer io.Writer,
	event runtime.AgentEvent,
) error {
	switch event.Type {
	case runtime.EventRunStarted:
		_, err := fmt.Fprintf(
			writer,
			"[Agent] Run started: %s\n",
			event.RunID,
		)
		return err

	case runtime.EventModelStarted:
		_, err := fmt.Fprintf(
			writer,
			"\n[Model %d] %s\n",
			event.ModelCall,
			event.Phase,
		)
		return err

	case runtime.EventTextDelta:
		_, err := fmt.Fprint(
			writer,
			event.Delta,
		)
		return err

	case runtime.EventModelFinished:
		_, err := fmt.Fprintf(
			writer,
			"\n[Model %d] finished: %s, tokens=%d\n",
			event.ModelCall,
			event.FinishReason,
			event.Usage.TotalTokens(),
		)
		return err

	case runtime.EventToolBatchStarted:
		_, err := fmt.Fprintf(
			writer,
			"[Tools] executing: %s\n",
			strings.Join(event.ToolNames, ", "),
		)
		return err

	case runtime.EventToolBatchFinished:
		_, err := fmt.Fprintf(
			writer,
			"[Tools] finished, errors=%d\n",
			event.ToolErrorCount,
		)
		return err

	case runtime.EventRunFinished:
		_, err := fmt.Fprintln(
			writer,
			"\n[Agent] Run succeeded",
		)
		return err

	case runtime.EventRunFailed:
		_, err := fmt.Fprintf(
			writer,
			"\n[Agent] Run failed: status=%s, error=%s\n",
			event.Status,
			event.Error,
		)
		return err

	case runtime.EventModelFailed:
		_, err := fmt.Fprintf(
			writer,
			"[model.failed] phase=%s call=%d error=%s\n",
			event.Phase,
			event.ModelCall,
			event.Error,
		)

		return err

	default:
		return nil
	}
}

func renderResult(
	stdout io.Writer,
	stderr io.Writer,
	result runtime.RunResult,
	runErr error,
) error {
	// RunState 初始化失败时可能没有状态。
	if result.Status != "" {
		if err := renderStats(stderr, result); err != nil {
			return errors.Join(runErr, err)
		}
	}

	if runErr != nil {
		return runErr
	}

	// stdout 只输出最终答案。
	_, err := fmt.Fprintln(
		stdout,
		result.Answer,
	)

	return err
}

func renderStats(
	writer io.Writer,
	result runtime.RunResult,
) error {
	_, err := fmt.Fprintf(
		writer,
		"\n"+
			"Status: %s\n"+
			"Model calls: %d\n"+
			"Tool calls: %d\n"+
			"Input tokens: %d\n"+
			"Output tokens: %d\n"+
			"Total tokens: %d\n"+
			"Duration: %s\n",
		result.Status,
		result.ModelCalls,
		result.ToolCalls,
		result.Usage.InputTokens,
		result.Usage.OutputTokens,
		result.Usage.TotalTokens(),
		result.FinishedAt.Sub(result.StartedAt),
	)

	if err != nil {
		return err
	}
	if result.ArtifactDir != "" {
		if _, err = fmt.Fprintf(writer, "Artifact directory: %s\n", result.ArtifactDir); err != nil {
			return err
		}
	}
	metrics := result.Metrics()
	if metrics.ObservedModelAttempts != 0 || metrics.ObservedToolBatches != 0 {
		_, err = fmt.Fprintf(writer, "Observed model attempts: %d (failed=%d, fallback=%d)\nModel invocation work: %s\nObserved tool batches: %d (failed=%d)\nReturned tool results: %d/%d (errors=%d)\nTool batch work: %s\n", metrics.ObservedModelAttempts, metrics.FailedModelAttempts, metrics.FallbackAttempts, metrics.ModelDuration, metrics.ObservedToolBatches, metrics.FailedToolBatches, metrics.ReturnedTools, metrics.RequestedTools, metrics.ToolErrors, metrics.ToolBatchDuration)
	}
	return err
}

// renderCodingResult keeps deterministic evidence on stderr and the model answer
// on stdout. A required verification failure is a CLI error, not a Run failure.
func renderCodingResult(stdout, stderr io.Writer, result coding.Result, runErr error) error {
	_, reportErr := fmt.Fprintf(stderr, "Task outcome: %s\nGo test evidence: %s (required=%t)\nWorkspace writes: %d (errors=%d)\n", result.TaskOutcome, result.Evidence.TestStatus, result.RequireGoTest, result.Evidence.SuccessfulWrites, result.Evidence.WriteErrors)
	renderErr := renderResult(stdout, stderr, result.Run, runErr)
	if runErr == nil {
		return errors.Join(renderErr, reportErr, result.VerificationError())
	}
	return errors.Join(renderErr, reportErr)
}
