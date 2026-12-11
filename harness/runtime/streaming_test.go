package runtime

import (
	"context"
	"errors"
	"hino/components/model"
	"hino/components/tool"
	"hino/schema"
	"reflect"
	"strings"
	"testing"
	"time"
)

type scriptedStreamingModel struct {
	*scriptedModel

	streamCalls int
}

var _ model.BaseChatModel = (*scriptedStreamingModel)(nil)

func (m *scriptedStreamingModel) Stream(ctx context.Context, input []*schema.Message, opts ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	m.streamCalls++
	msg, err := m.scriptedModel.Generate(ctx, input, opts...)
	if err != nil {
		return nil, err
	}
	if msg == nil {
		return schema.StreamReaderFromArray([]*schema.Message{nil}), nil
	}
	var chunks []*schema.Message
	for _, r := range msg.Content {
		chunks = append(chunks, &schema.Message{Content: string(r)})
	}
	msg.Content = ""
	chunks = append(chunks, msg)
	return schema.StreamReaderFromArray(chunks), nil
}

// collectStream 先消费全部事件，再读取最终结果。
func collectStream[T any](
	t *testing.T,
	ctx context.Context,
	events <-chan AgentEvent,
	results <-chan StreamResult[T],
) ([]AgentEvent, StreamResult[T]) {
	t.Helper()

	var received []AgentEvent

	for {
		select {
		case event, ok := <-events:
			if !ok {
				select {
				case result, ok := <-results:
					if !ok {
						t.Fatal("missing stream result")
					}

					return received, result

				case <-ctx.Done():
					t.Fatal("timed out waiting for result")
				}
			}

			received = append(received, event)

		case <-ctx.Done():
			t.Fatal("timed out waiting for events")
		}
	}
}

func assertEventTypes(
	t *testing.T,
	events []AgentEvent,
	want []EventType,
) {
	t.Helper()

	var got []EventType

	for _, event := range events {
		got = append(got, event.Type)
	}

	if !reflect.DeepEqual(got, want) {
		t.Fatalf(
			"events=%v, want=%v",
			got,
			want,
		)
	}
}

func assertEventMetadata(
	t *testing.T,
	events []AgentEvent,
	runID string,
) {
	t.Helper()

	for i, event := range events {
		if event.RunID != runID {
			t.Fatal("incorrect run id")
		}

		if event.Sequence != int64(i+1) {
			t.Fatalf(
				"sequence=%d, want=%d",
				event.Sequence,
				i+1,
			)
		}

		if event.Timestamp.IsZero() {
			t.Fatal("missing timestamp")
		}
	}
}

func TestRunStream(t *testing.T) {
	mock := &scriptedStreamingModel{
		scriptedModel: &scriptedModel{
			steps: []modelStep{
				{
					response: makeStopResponse("你好"),
				},
			},
		},
	}

	agent := newTestAgent(
		t,
		mock,
		tool.NewRegistry(),
		RunBudget{MaxModelCalls: 5},
		8192,
	)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		5*time.Second,
	)
	defer cancel()

	events, results := agent.RunStream(
		ctx,
		"run_001",
		"Say hello",
	)

	received, outcome := collectStream(
		t,
		ctx,
		events,
		results,
	)

	if outcome.Err != nil {
		t.Fatal(outcome.Err)
	}

	result := outcome.Result

	assertRunResult(
		t,
		result,
		RunSucceeded,
		1,
		0,
		1,
	)

	assertEventTypes(t, received, []EventType{
		EventRunStarted,
		EventModelStarted,
		EventTextDelta,
		EventTextDelta,
		EventModelFinished,
		EventRunFinished,
	})

	assertEventMetadata(
		t,
		received,
		"run_001",
	)

	var content strings.Builder

	for _, event := range received {
		if event.Type == EventTextDelta {
			content.WriteString(event.Delta)

			if event.Phase != PhaseReAct {
				t.Fatal("incorrect phase")
			}

			if event.ModelCall != 1 {
				t.Fatal("incorrect model call index")
			}
		}
	}

	if content.String() != "你好" {
		t.Fatal("incorrect text deltas")
	}

	if result.Answer != content.String() {
		t.Fatal("final answer differs from deltas")
	}

	if mock.streamCalls != 1 {
		t.Fatal("stream was not called")
	}

	if result.Usage.TotalTokens() != 120 {
		t.Fatal("incorrect usage")
	}

	// 最终结果只发送一次。
	if _, ok := <-results; ok {
		t.Fatal("result channel was not closed")
	}
}

func TestRunStreamSingleChunk(t *testing.T) {
	mock := &scriptedModel{
		steps: []modelStep{
			{
				response: makeStopResponse("Hello"),
			},
		},
	}

	agent := newTestAgent(
		t,
		mock,
		tool.NewRegistry(),
		RunBudget{MaxModelCalls: 5},
		8192,
	)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		5*time.Second,
	)
	defer cancel()

	events, results := agent.RunStream(
		ctx,
		"run_001",
		"Say hello",
	)

	received, outcome := collectStream(
		t,
		ctx,
		events,
		results,
	)

	if outcome.Err != nil {
		t.Fatal(outcome.Err)
	}

	assertRunResult(
		t,
		outcome.Result,
		RunSucceeded,
		1,
		0,
		1,
	)

	assertEventTypes(t, received, []EventType{
		EventRunStarted,
		EventModelStarted,
		EventTextDelta,
		EventModelFinished,
		EventRunFinished,
	})

	if outcome.Result.Answer != "Hello" {
		t.Fatal("incorrect single-chunk answer")
	}
}

func TestRunStreamToolCalls(t *testing.T) {
	registry := newPortRegistry(
		t,
		successfulPortHandler,
	)

	mock := &scriptedStreamingModel{
		scriptedModel: &scriptedModel{
			steps: []modelStep{
				{
					response: makeToolResponse(
						makePortCall("call_001", 99999),
					),
				},
				{
					response: makeToolResponse(
						makePortCall("call_002", 8090),
					),
				},
				{
					response: makeStopResponse("OK"),
				},
			},
		},
	}

	agent := newTestAgent(
		t,
		mock,
		registry,
		RunBudget{
			MaxModelCalls: 5,
			MaxToolCalls:  5,
		},
		8192,
	)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		5*time.Second,
	)
	defer cancel()

	events, results := agent.RunStream(
		ctx,
		"run_001",
		"Check port 8090",
	)

	received, outcome := collectStream(
		t,
		ctx,
		events,
		results,
	)

	if outcome.Err != nil {
		t.Fatal(outcome.Err)
	}

	result := outcome.Result

	assertRunResult(
		t,
		result,
		RunSucceeded,
		3,
		2,
		3,
	)

	assertEventTypes(t, received, []EventType{
		EventRunStarted,

		EventModelStarted,
		EventModelFinished,
		EventToolBatchStarted,
		EventToolBatchFinished,

		EventModelStarted,
		EventModelFinished,
		EventToolBatchStarted,
		EventToolBatchFinished,

		EventModelStarted,
		EventTextDelta,
		EventTextDelta,
		EventModelFinished,

		EventRunFinished,
	})

	var errorCounts []int

	for _, event := range received {
		if event.Type == EventToolBatchFinished {
			errorCounts = append(
				errorCounts,
				event.ToolErrorCount,
			)

			if !reflect.DeepEqual(
				event.ToolNames,
				[]string{"query_port"},
			) {
				t.Fatal("incorrect tool names")
			}
		}
	}

	if !reflect.DeepEqual(errorCounts, []int{1, 0}) {
		t.Fatalf(
			"unexpected tool error counts: %v",
			errorCounts,
		)
	}

	if result.Answer != "OK" {
		t.Fatal("incorrect answer")
	}

	if mock.streamCalls != 3 {
		t.Fatal("incorrect stream call count")
	}

	if result.Usage.TotalTokens() != 360 {
		t.Fatal("incorrect usage")
	}

	if !result.Steps[0].ToolResults[0].IsError {
		t.Fatal("first tool call should fail")
	}

	if result.Steps[1].ToolResults[0].IsError {
		t.Fatal("second tool call should succeed")
	}
}

func TestRunStreamBudget(t *testing.T) {
	mock := &scriptedStreamingModel{
		scriptedModel: &scriptedModel{
			steps: []modelStep{
				{
					response: makeToolResponse(
						makePortCall("call_001", 8090),
					),
				},
			},
		},
	}

	agent := newTestAgent(
		t,
		mock,
		newPortRegistry(t, successfulPortHandler),
		RunBudget{
			MaxModelCalls: 1,
			MaxToolCalls:  1,
		},
		8192,
	)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		5*time.Second,
	)
	defer cancel()

	events, results := agent.RunStream(
		ctx,
		"run_001",
		"Check port",
	)

	received, outcome := collectStream(
		t,
		ctx,
		events,
		results,
	)

	if !errors.Is(
		outcome.Err,
		ErrModelBudgetExceeded,
	) {
		t.Fatalf(
			"unexpected error: %v",
			outcome.Err,
		)
	}

	assertRunResult(
		t,
		outcome.Result,
		RunBudgetExceeded,
		1,
		1,
		1,
	)

	assertEventTypes(t, received, []EventType{
		EventRunStarted,
		EventModelStarted,
		EventModelFinished,
		EventToolBatchStarted,
		EventToolBatchFinished,
		EventRunFailed,
	})

	last := received[len(received)-1]

	if last.Status != RunBudgetExceeded {
		t.Fatal("incorrect terminal status")
	}

	if mock.streamCalls != 1 {
		t.Fatal("stream bypassed model budget")
	}
}

func TestRunStreamCanceled(t *testing.T) {
	mock := &scriptedStreamingModel{
		scriptedModel: &scriptedModel{
			steps: []modelStep{
				{
					response: makeStopResponse(
						strings.Repeat("x", 1000),
					),
				},
			},
		},
	}

	agent := newTestAgent(
		t,
		mock,
		tool.NewRegistry(),
		RunBudget{MaxModelCalls: 5},
		8192,
	)

	ctx, cancel := context.WithCancel(
		context.Background(),
	)
	defer cancel()

	events, results := agent.RunStream(
		ctx,
		"run_001",
		"Generate text",
	)

	timer := time.NewTimer(5 * time.Second)
	defer timer.Stop()

	// 等待 Streaming 真正开始。
waitForDelta:
	for {
		select {
		case event, ok := <-events:
			if !ok {
				t.Fatal("stream closed before text delta")
			}

			if event.Type == EventTextDelta {
				break waitForDelta
			}

		case <-timer.C:
			t.Fatal("timed out waiting for text delta")
		}
	}

	// 停止消费事件，并取消 Context。
	cancel()

	// 不继续读取 Events，也必须能获得最终结果。
	select {
	case outcome, ok := <-results:
		if !ok {
			t.Fatal("missing result")
		}

		if !errors.Is(outcome.Err, context.Canceled) {
			t.Fatalf(
				"unexpected error: %v",
				outcome.Err,
			)
		}

		if outcome.Result.Status != RunCanceled {
			t.Fatal("expected canceled run")
		}

		if outcome.Result.Answer != "" {
			t.Fatal("canceled run returned an answer")
		}

	case <-timer.C:
		t.Fatal("runtime blocked after cancellation")
	}

	// 验证 Event Channel 最终被关闭。
	for {
		select {
		case _, ok := <-events:
			if !ok {
				return
			}

		case <-timer.C:
			t.Fatal("event channel was not closed")
		}
	}
}

func TestRunPlannedStream(t *testing.T) {
	const rejectedAnswer = "Incorrect candidate"
	const finalAnswer = "Correct final answer"

	mock := &scriptedStreamingModel{
		scriptedModel: &scriptedModel{
			steps: []modelStep{
				// 1. Planner
				{
					response: makeStopResponse(
						`{"steps":["Task A"]}`,
					),
				},

				// 2. Task A
				{
					response: makeStopResponse(
						"Report A",
					),
				},

				// 3. Synthesis
				{
					response: makeStopResponse(
						rejectedAnswer,
					),
				},

				// 4. Verification
				{
					response: makeStopResponse(
						`{"passed":false,"feedback":"Missing evidence"}`,
					),
				},

				// 5. Replanner
				{
					response: makeStopResponse(
						`{"steps":["Task B"]}`,
					),
				},

				// 6. Task B
				{
					response: makeStopResponse(
						"Report B",
					),
				},

				// 7. Synthesis
				{
					response: makeStopResponse(
						finalAnswer,
					),
				},

				// 8. Verification
				{
					response: makeStopResponse(
						`{"passed":true,"feedback":"Complete"}`,
					),
				},
			},
		},
	}

	agent := newTestAgent(
		t,
		mock,
		tool.NewRegistry(),
		RunBudget{MaxModelCalls: 10},
		8192,
	)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		5*time.Second,
	)
	defer cancel()

	events, results := agent.RunPlannedStream(
		ctx,
		"run_001",
		"Complete task",
	)

	received, outcome := collectStream(
		t,
		ctx,
		events,
		results,
	)

	if outcome.Err != nil {
		t.Fatal(outcome.Err)
	}

	result := outcome.Result

	assertRunResult(
		t,
		result.RunResult,
		RunSucceeded,
		8,
		0,
		8,
	)

	assertEventMetadata(
		t,
		received,
		"run_001",
	)

	if result.Answer != finalAnswer {
		t.Fatal("incorrect final answer")
	}

	if len(result.Completed) != 2 {
		t.Fatal("incorrect completed task count")
	}

	if len(result.Replans) != 1 {
		t.Fatal("incorrect replan count")
	}

	if len(result.Verifications) != 2 {
		t.Fatal("incorrect verification count")
	}

	var startedPhases []ModelPhase
	var finishedPhases []ModelPhase

	var text strings.Builder

	for _, event := range received {
		switch event.Type {
		case EventModelStarted:
			startedPhases = append(
				startedPhases,
				event.Phase,
			)

			if event.ModelCall != len(startedPhases) {
				t.Fatal("incorrect model call index")
			}

		case EventModelFinished:
			finishedPhases = append(
				finishedPhases,
				event.Phase,
			)

		case EventTextDelta:
			if event.Phase != PhaseTask {
				t.Fatal("internal output was streamed")
			}

			text.WriteString(event.Delta)
		}
	}

	wantPhases := []ModelPhase{
		PhasePlanning,
		PhaseTask,
		PhaseSynthesis,
		PhaseVerify,
		PhaseReplan,
		PhaseTask,
		PhaseSynthesis,
		PhaseVerify,
	}

	if !reflect.DeepEqual(
		startedPhases,
		wantPhases,
	) {
		t.Fatalf(
			"incorrect started phases: %v",
			startedPhases,
		)
	}

	if !reflect.DeepEqual(
		finishedPhases,
		wantPhases,
	) {
		t.Fatalf(
			"incorrect finished phases: %v",
			finishedPhases,
		)
	}

	// 只有两个子任务的执行报告被流式输出。
	if text.String() != "Report AReport B" {
		t.Fatalf(
			"unexpected streamed content: %q",
			text.String(),
		)
	}

	// Planner、Synthesis、Verifier 等使用 Generate。
	if mock.streamCalls != 2 {
		t.Fatalf(
			"stream calls=%d, want=2",
			mock.streamCalls,
		)
	}

	if len(mock.requests) != 8 {
		t.Fatal("incorrect total model calls")
	}

	if result.Usage.TotalTokens() != 960 {
		t.Fatal("incorrect cumulative usage")
	}

	last := received[len(received)-1]

	if last.Type != EventRunFinished ||
		last.Status != RunSucceeded {
		t.Fatal("incorrect terminal event")
	}
}

func TestRunStreamParity(t *testing.T) {
	newMock := func() *scriptedStreamingModel {
		return &scriptedStreamingModel{
			scriptedModel: &scriptedModel{
				steps: []modelStep{
					{
						response: makeToolResponse(
							makePortCall("call_001", 8090),
						),
					},
					{
						response: makeStopResponse(
							"Port is occupied",
						),
					},
				},
			},
		}
	}

	syncMock := newMock()
	streamMock := newMock()

	registry := newPortRegistry(
		t,
		successfulPortHandler,
	)

	budget := RunBudget{
		MaxModelCalls: 5,
		MaxToolCalls:  5,
	}

	syncAgent := newTestAgent(
		t,
		syncMock,
		registry,
		budget,
		8192,
	)

	streamAgent := newTestAgent(
		t,
		streamMock,
		registry,
		budget,
		8192,
	)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		5*time.Second,
	)
	defer cancel()

	syncResult, err := syncAgent.Run(
		ctx,
		"run_sync",
		"Check port",
	)
	if err != nil {
		t.Fatal(err)
	}

	events, results := streamAgent.RunStream(
		ctx,
		"run_stream",
		"Check port",
	)

	_, outcome := collectStream(
		t,
		ctx,
		events,
		results,
	)

	if outcome.Err != nil {
		t.Fatal(outcome.Err)
	}

	streamResult := outcome.Result

	if syncResult.Status != streamResult.Status ||
		syncResult.Answer != streamResult.Answer ||
		syncResult.ModelCalls != streamResult.ModelCalls ||
		syncResult.ToolCalls != streamResult.ToolCalls ||
		syncResult.Usage != streamResult.Usage {
		t.Fatal("streaming changed execution semantics")
	}

	if !reflect.DeepEqual(
		syncResult.History,
		streamResult.History,
	) {
		t.Fatal("streaming changed message history")
	}

	if syncMock.streamCalls != 0 {
		t.Fatal("synchronous run called Stream")
	}

	if streamMock.streamCalls != 2 {
		t.Fatal("streaming run did not call Stream")
	}
}
