package cli

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"hino/harness/runtime"
)

func TestStreamRendererTaskIsolation(t *testing.T) {
	var output bytes.Buffer

	renderer := newStreamRenderer(&output)

	events := []runtime.AgentEvent{
		{
			Type:      runtime.EventModelStarted,
			TaskID:    "A",
			ModelCall: 1,
			Phase:     runtime.PhaseTask,
		},
		{
			Type:      runtime.EventModelStarted,
			TaskID:    "B",
			ModelCall: 2,
			Phase:     runtime.PhaseTask,
		},
		{
			Type:      runtime.EventTextDelta,
			TaskID:    "A",
			ModelCall: 1,
			Delta:     "port=",
		},
		{
			Type:      runtime.EventTextDelta,
			TaskID:    "B",
			ModelCall: 2,
			Delta:     "address ",
		},
		{
			Type:      runtime.EventTextDelta,
			TaskID:    "A",
			ModelCall: 1,
			Delta:     "8080",
		},
		{
			Type:      runtime.EventTextDelta,
			TaskID:    "B",
			ModelCall: 2,
			Delta:     "already in use",
		},
		{
			Type:      runtime.EventModelFinished,
			TaskID:    "B",
			ModelCall: 2,
		},
		{
			Type:      runtime.EventModelFinished,
			TaskID:    "A",
			ModelCall: 1,
		},
	}

	for _, event := range events {
		if err := renderer.Render(event); err != nil {
			t.Fatal(err)
		}
	}

	logs := output.String()

	assertContains(
		t,
		logs,
		"[Task A] [Model 1] task",
	)

	assertContains(
		t,
		logs,
		"[Task B] [Model 2] task",
	)

	assertContains(
		t,
		logs,
		"[Task A] [Model 1] output:\nport=8080\n",
	)

	assertContains(
		t,
		logs,
		"[Task B] [Model 2] output:\naddress already in use\n",
	)

	if len(renderer.buffers) != 0 {
		t.Fatal("completed task buffers were not released")
	}
}

func TestStreamRendererMultipleModelCalls(t *testing.T) {
	var output bytes.Buffer

	renderer := newStreamRenderer(&output)

	events := []runtime.AgentEvent{
		{
			Type:      runtime.EventTextDelta,
			TaskID:    "A",
			ModelCall: 1,
			Delta:     "first response",
		},
		{
			Type:      runtime.EventModelFinished,
			TaskID:    "A",
			ModelCall: 1,
		},
		{
			Type:      runtime.EventTextDelta,
			TaskID:    "A",
			ModelCall: 2,
			Delta:     "second response",
		},
		{
			Type:      runtime.EventModelFinished,
			TaskID:    "A",
			ModelCall: 2,
		},
	}

	for _, event := range events {
		if err := renderer.Render(event); err != nil {
			t.Fatal(err)
		}
	}

	logs := output.String()

	assertContains(
		t,
		logs,
		"[Task A] [Model 1] output:\nfirst response\n",
	)

	assertContains(
		t,
		logs,
		"[Task A] [Model 2] output:\nsecond response\n",
	)

	if len(renderer.buffers) != 0 {
		t.Fatal("model output buffers were not released")
	}
}

func TestStreamRendererModelFailed(t *testing.T) {
	var output bytes.Buffer

	renderer := newStreamRenderer(&output)

	if err := renderer.Render(
		runtime.AgentEvent{
			Type:      runtime.EventTextDelta,
			TaskID:    "A",
			ModelCall: 1,
			Delta:     "partial response",
		},
	); err != nil {
		t.Fatal(err)
	}

	if err := renderer.Render(
		runtime.AgentEvent{
			Type:      runtime.EventModelFailed,
			TaskID:    "A",
			ModelCall: 1,
			Phase:     runtime.PhaseTask,
			Error:     "model timeout",
		},
	); err != nil {
		t.Fatal(err)
	}

	logs := output.String()

	assertContains(
		t,
		logs,
		"[Task A] [Model 1] output:\npartial response\n",
	)

	assertContains(
		t,
		logs,
		"[Task A] [model.failed]",
	)

	assertContains(t, logs, "model timeout")

	if len(renderer.buffers) != 0 {
		t.Fatal("failed model buffer was not released")
	}
}

func TestStreamRendererBackwardCompatibility(t *testing.T) {
	events := []runtime.AgentEvent{
		{
			Type:  runtime.EventRunStarted,
			RunID: "run-001",
		},
		{
			Type:      runtime.EventModelStarted,
			ModelCall: 1,
			Phase:     runtime.PhaseReAct,
		},
		{
			Type:      runtime.EventTextDelta,
			ModelCall: 1,
			Delta:     "Hello",
		},
		{
			Type:      runtime.EventTextDelta,
			ModelCall: 1,
			Delta:     " Agent",
		},
		{
			Type:      runtime.EventModelFinished,
			ModelCall: 1,
		},
		{
			Type: runtime.EventRunFinished,
		},
	}

	var expected bytes.Buffer
	var actual bytes.Buffer

	renderer := newStreamRenderer(&actual)

	for _, event := range events {
		if err := renderEvent(
			&expected,
			event,
		); err != nil {
			t.Fatal(err)
		}

		if err := renderer.Render(event); err != nil {
			t.Fatal(err)
		}
	}

	if actual.String() != expected.String() {
		t.Fatalf(
			"want %q, got %q",
			expected.String(),
			actual.String(),
		)
	}
}

type streamFailWriter struct {
	err error
}

func (w streamFailWriter) Write(
	p []byte,
) (int, error) {
	return 0, w.err
}

func TestConsumeDAGStreamWriterError(t *testing.T) {
	expectedErr := errors.New("writer failed")

	ctx, cancel := context.WithCancel(
		context.Background(),
	)
	defer cancel()

	events := make(chan runtime.AgentEvent, 3)

	results := make(
		chan runtime.StreamResult[runtime.DAGRunResult],
		1,
	)

	events <- runtime.AgentEvent{
		Type:  runtime.EventRunStarted,
		RunID: "run-001",
	}

	events <- runtime.AgentEvent{
		Type:      runtime.EventModelStarted,
		TaskID:    "A",
		ModelCall: 1,
	}

	events <- runtime.AgentEvent{
		Type:      runtime.EventModelFinished,
		TaskID:    "A",
		ModelCall: 1,
	}

	close(events)

	results <- runtime.StreamResult[runtime.DAGRunResult]{
		Result: runtime.DAGRunResult{
			RunResult: runtime.RunResult{
				RunID:  "run-001",
				Status: runtime.RunCanceled,
			},
		},
		Err: context.Canceled,
	}

	close(results)

	result, err := consumeStream(
		events,
		results,
		streamFailWriter{
			err: expectedErr,
		},
		cancel,
	)

	if !errors.Is(err, expectedErr) {
		t.Fatal("writer error was lost")
	}

	if !errors.Is(err, context.Canceled) {
		t.Fatal("runtime error was lost")
	}

	if ctx.Err() == nil {
		t.Fatal("writer failure did not cancel context")
	}

	if result.Status != runtime.RunCanceled {
		t.Fatal("runtime result was lost")
	}

	if len(events) != 0 {
		t.Fatal("event channel was not drained")
	}
}
