package runtime

import (
	"context"
	"errors"
	"testing"
)

func TestEmitterCanceled(t *testing.T) {
	events := make(chan AgentEvent, 1)

	emitter := newEventEmitter("run_001", events)

	// 填满 Channel。
	err := emitter.emit(
		context.Background(),
		AgentEvent{
			Type: EventRunStarted,
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(
		context.Background(),
	)
	cancel()

	// 此时 Channel 已满，无法继续发送。
	// 但 Context 已取消，因此 emit 不应阻塞。
	err = emitter.emit(
		ctx,
		AgentEvent{
			Type: EventModelStarted,
		},
	)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("unexpected error: %v", err)
	}
}
