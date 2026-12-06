package runtime

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"
)

func TestEventEmitterConcurrent(t *testing.T) {
	const eventCount = 100

	events := make(chan AgentEvent, eventCount)

	emitter := newEventEmitter(
		"run-001",
		events,
	)

	var wg sync.WaitGroup

	for i := 0; i < eventCount; i++ {
		wg.Add(1)

		go func(i int) {
			defer wg.Done()

			err := emitter.emit(
				context.Background(),
				AgentEvent{
					Type:   EventModelStarted,
					TaskID: fmt.Sprintf("task-%d", i),
				},
			)
			if err != nil {
				t.Error(err)
			}
		}(i)
	}

	wg.Wait()
	close(events)

	var sequence int64

	taskIDs := make(map[string]bool)

	for event := range events {
		sequence++

		if event.Sequence != sequence {
			t.Fatalf(
				"want sequence=%d got=%d",
				sequence,
				event.Sequence,
			)
		}

		if event.RunID != "run-001" {
			t.Fatal("incorrect RunID")
		}

		if event.Timestamp.IsZero() {
			t.Fatal("missing timestamp")
		}

		if taskIDs[event.TaskID] {
			t.Fatal("duplicate task event")
		}

		taskIDs[event.TaskID] = true
	}

	if sequence != eventCount {
		t.Fatal("events were lost")
	}
}

func TestEventEmitterCanceledSend(t *testing.T) {
	events := make(chan AgentEvent, 1)

	emitter := newEventEmitter("run-001", events)

	// 填满 Channel。
	if err := emitter.emit(
		context.Background(),
		AgentEvent{Type: EventModelStarted},
	); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(
		context.Background(),
		30*time.Millisecond,
	)
	defer cancel()

	err := emitter.emit(
		ctx,
		AgentEvent{Type: EventModelFinished},
	)

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("unexpected error: %v", err)
	}

	first := <-events

	if first.Sequence != 1 {
		t.Fatal("incorrect first sequence")
	}

	// 发送失败不应永久占用 Mutex，也不消耗序号。
	if err := emitter.emit(
		context.Background(),
		AgentEvent{Type: EventRunFinished},
	); err != nil {
		t.Fatal(err)
	}

	second := <-events

	if second.Sequence != 2 {
		t.Fatal("unexpected sequence gap")
	}
}
