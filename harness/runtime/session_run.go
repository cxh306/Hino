package runtime

import (
	"context"
	"strings"
)

// RunInSession creates a fresh ReAct Run using previously committed dialogue.
func (a *Agent) RunInSession(ctx context.Context, session *Session, runID, prompt string) (RunResult, error) {
	return a.runInSession(ctx, session, runID, prompt, nil)
}

func (a *Agent) runInSession(ctx context.Context, session *Session, runID, prompt string, emitter *eventEmitter) (result RunResult, err error) {
	if strings.TrimSpace(prompt) == "" {
		return RunResult{}, ErrInvalidPrompt
	}
	if err := ctx.Err(); err != nil {
		return RunResult{}, err
	}
	history, err := session.begin()
	if err != nil {
		return RunResult{}, err
	}
	defer func() { session.complete(prompt, result.Answer, err == nil && result.Status == RunSucceeded) }()
	return a.runWithHistory(ctx, runID, prompt, history, emitter)
}

func (a *Agent) RunInSessionStream(ctx context.Context, session *Session, runID, prompt string) (<-chan AgentEvent, <-chan StreamResult[RunResult]) {
	return streamReAct(ctx, runID, func(emitter *eventEmitter) (RunResult, error) {
		return a.runInSession(ctx, session, runID, prompt, emitter)
	})
}
