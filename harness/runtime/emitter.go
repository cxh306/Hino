package runtime

import (
	"context"
	"sync"
	"time"
)

type eventEmitter struct {
	mu sync.Mutex

	runID    string
	sequence int64

	events chan<- AgentEvent
}

func newEventEmitter(
	runID string,
	events chan<- AgentEvent,
) *eventEmitter {
	return &eventEmitter{runID: runID, events: events}
}

func (e *eventEmitter) emit(
	ctx context.Context,
	event AgentEvent,
) error {
	if e == nil {
		return nil
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	e.mu.Lock()
	defer e.mu.Unlock()

	if err := ctx.Err(); err != nil {
		return err
	}

	event.RunID = e.runID
	event.Sequence = e.sequence + 1
	event.Timestamp = time.Now()

	select {
	case e.events <- event:
		e.sequence = event.Sequence
		return nil

	case <-ctx.Done():
		return ctx.Err()
	}
}
