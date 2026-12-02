package runtime

import (
	"context"
	"time"
)

type eventEmitter struct {
	runID    string
	sequence int64
	events   chan<- AgentEvent
}

func newEventEmitter(
	runID string,
	events chan<- AgentEvent,
) *eventEmitter {
	return &eventEmitter{runID, 0, events}
}

func (e *eventEmitter) emit(
	ctx context.Context,
	event AgentEvent,
) error {
	event.RunID = e.runID
	event.Sequence = e.sequence + 1
	event.Timestamp = time.Now()
	select {
	case e.events <- event:
		e.sequence++
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
