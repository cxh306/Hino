package cli

import (
	"context"
	"errors"
	"fmt"
	"io"

	"hino/harness/runtime"
)

func runCheckpoint(ctx context.Context, agent *runtime.Agent, config Config, runID string, stdout, stderr io.Writer) (err error) {
	file, err := runtime.OpenCheckpointFile(config.CheckpointFile)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	var result runtime.RunResult
	if config.Resume {
		result, err = agent.ResumeCheckpoint(ctx, file, config.PauseAfterTurns)
	} else {
		result, err = agent.RunCheckpoint(ctx, file, runID, config.Prompt, config.PauseAfterTurns)
	}
	if err == nil && result.Status == runtime.RunPaused {
		if err := renderStats(stderr, result); err != nil {
			return err
		}
		_, err = fmt.Fprintf(stderr, "Run paused. Resume with --checkpoint-file %q --resume (same model/budget configuration).\n", config.CheckpointFile)
		return err
	}
	return renderResult(stdout, stderr, result, err)
}
