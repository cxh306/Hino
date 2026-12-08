package runtime

import (
	"context"
	"fmt"
	"time"
)

// The first checkpoint implementation supports standalone non-streaming ReAct.
// Artifact stores are run-local and cannot be reopened by this implementation.
func (a *Agent) checkCheckpointOptions(pauseAfter int) error {
	if pauseAfter < 0 || a.config.ArtifactRoot != "" {
		return fmt.Errorf("%w: checkpoint requires nonnegative pause count and no artifact offloading", ErrInvalidCheckpoint)
	}
	return nil
}

func (a *Agent) RunCheckpoint(ctx context.Context, file *CheckpointFile, runID, goal string, pauseAfter int) (RunResult, error) {
	if err := a.checkCheckpointOptions(pauseAfter); err != nil {
		return RunResult{}, err
	}
	if err := ctx.Err(); err != nil {
		return RunResult{}, err
	}
	if err := file.requireNew(); err != nil {
		return RunResult{}, err
	}
	state, err := a.startRun(runID, goal)
	if err != nil {
		return RunResult{}, err
	}
	if err := a.loadRunMemory(ctx, state, goal); err != nil {
		return finishRun(ctx, state, "", err)
	}
	if err := a.saveCheckpoint(file, state, goal, checkpointReady); err != nil {
		return finishRun(ctx, state, "", err)
	}
	return a.runCheckpointLoop(ctx, file, state, goal, pauseAfter)
}

func (a *Agent) ResumeCheckpoint(ctx context.Context, file *CheckpointFile, pauseAfter int) (RunResult, error) {
	if err := a.checkCheckpointOptions(pauseAfter); err != nil {
		return RunResult{}, err
	}
	if err := ctx.Err(); err != nil {
		return RunResult{}, err
	}
	doc, err := file.load()
	if err != nil {
		return RunResult{}, err
	}
	if doc.Phase == checkpointInFlight {
		return RunResult{}, ErrCheckpointUncertain
	}
	if err := validateCheckpoint(doc, a.config.Budget, a.config.SystemPrompt); err != nil {
		return RunResult{}, err
	}
	if doc.Phase == checkpointCompleted {
		return doc.Result.Clone(), nil
	}
	state, err := NewRunState(doc.Result.RunID, doc.Result.History, doc.Budget)
	if err != nil {
		return RunResult{}, err
	}
	// Restore before publishing state to any execution goroutine. Runtime handles,
	// permissions and callbacks come from the newly constructed Agent, not JSON.
	state.result = doc.Result.Clone()
	state.tracker.modelCalls = doc.Result.ModelCalls
	state.tracker.toolCalls = doc.Result.ToolCalls
	state.lastModelCall = doc.Result.ModelCalls
	state.hasSummary = doc.HasSummary
	if err := a.loadRunMemory(ctx, state, doc.Goal); err != nil {
		return finishRun(ctx, state, "", err)
	}
	return a.runCheckpointLoop(ctx, file, state, doc.Goal, pauseAfter)
}

func (a *Agent) saveCheckpoint(file *CheckpointFile, state *RunState, goal string, phase checkpointPhase) error {
	return file.save(checkpointDocument{Version: 1, Phase: phase, Goal: goal, Budget: a.config.Budget, HasSummary: state.hasSummary, Result: state.Snapshot()})
}

func (a *Agent) runCheckpointLoop(ctx context.Context, file *CheckpointFile, state *RunState, goal string, pauseAfter int) (RunResult, error) {
	infos := a.runToolInfos(state)
	for turns := 0; ; {
		// Cancellation at a safe boundary leaves the ready checkpoint available.
		if err := ctx.Err(); err != nil {
			return finishRun(ctx, state, "", err)
		}
		// Persist uncertainty BEFORE any model/summary/tool call can execute.
		if err := a.saveCheckpoint(file, state, goal, checkpointInFlight); err != nil {
			return finishRun(ctx, state, "", err)
		}
		message, done, err := a.runIteration(ctx, state, infos, PhaseReAct)
		if err != nil {
			return finishRun(ctx, state, "", err)
		} // leave in_flight on disk
		if done {
			result, err := finishRun(ctx, state, message.Content, nil)
			if err != nil {
				return result, err
			}
			if err := a.saveCheckpoint(file, state, goal, checkpointCompleted); err != nil {
				return result, fmt.Errorf("save completed checkpoint: %w", err)
			}
			return result, nil
		}
		// runIteration has returned, including executeTurn's deferred RecordStep.
		if err := a.saveCheckpoint(file, state, goal, checkpointReady); err != nil {
			return finishRun(ctx, state, "", err)
		}
		turns++
		if pauseAfter > 0 && turns >= pauseAfter {
			result := state.Snapshot()
			result.Status = RunPaused // persisted state stays running at safe boundary
			result.FinishedAt = time.Now()
			return result, nil
		}
	}
}
