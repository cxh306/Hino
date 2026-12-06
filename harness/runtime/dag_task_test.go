package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"
	"time"

	"hino/framework/graph"
	"hino/schema"
)

func TestDAGTaskHistoryIsolation(t *testing.T) {
	parent := newDAGPlannerTestState(
		t,
		RunBudget{
			MaxModelCalls: 10,
			MaxToolCalls:  10,
		},
	)

	events := make(chan AgentEvent, 4)

	parent.emitter = newEventEmitter(
		parent.result.RunID,
		events,
	)

	parent.toolGate = make(toolGate, 1)

	first, err := newTaskRunState(
		parent,
		"A",
		[]schema.Message{
			schema.SystemMessage("task A system"),
			schema.UserMessage("task A goal"),
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	second, err := newTaskRunState(
		parent,
		"B",
		[]schema.Message{
			schema.SystemMessage("task B system"),
			schema.UserMessage("task B goal"),
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	if err := first.AppendMessages(
		schema.AssistantMessage("task A answer"),
	); err != nil {
		t.Fatal(err)
	}

	if err := second.AppendMessages(
		schema.AssistantMessage("task B answer"),
	); err != nil {
		t.Fatal(err)
	}

	if len(parent.Snapshot().History) != 2 {
		t.Fatal("parent history was modified")
	}

	firstHistory := first.Snapshot().History
	secondHistory := second.Snapshot().History

	if firstHistory[2].Content != "task A answer" {
		t.Fatal("incorrect task A history")
	}

	if secondHistory[2].Content != "task B answer" {
		t.Fatal("incorrect task B history")
	}

	if first.tracker != parent.tracker ||
		second.tracker != parent.tracker {
		t.Fatal("budget tracker is not shared")
	}

	if first.emitter != parent.emitter ||
		second.emitter != parent.emitter {
		t.Fatal("event emitter is not shared")
	}

	if first.toolGate != parent.toolGate ||
		second.toolGate != parent.toolGate {
		t.Fatal("tool gate is not shared")
	}

	if err := first.emit(
		context.Background(),
		AgentEvent{Type: EventModelStarted},
	); err != nil {
		t.Fatal(err)
	}

	if err := second.emit(
		context.Background(),
		AgentEvent{Type: EventModelStarted},
	); err != nil {
		t.Fatal(err)
	}

	firstEvent := <-events
	secondEvent := <-events

	if firstEvent.TaskID != "A" ||
		secondEvent.TaskID != "B" {
		t.Fatal("incorrect event task attribution")
	}

	if firstEvent.Sequence != 1 ||
		secondEvent.Sequence != 2 {
		t.Fatal("events did not share sequence")
	}
}

func TestDAGTaskDependencyInput(t *testing.T) {
	task := DAGTask{
		ID:        "check_port",
		Goal:      "检查端口",
		DependsOn: []string{"read_config"},
	}

	dependency := DAGTaskResult{
		TaskID: "read_config",
		Goal:   "读取配置",
		Answer: "端口为8080",
	}

	prompt, err := buildDAGTaskPrompt(
		task,
		graph.NodeInput{
			"read_config": dependency,
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	var payload struct {
		TaskID       string                   `json:"task_id"`
		Goal         string                   `json:"goal"`
		Dependencies map[string]DAGTaskResult `json:"dependencies"`
	}

	if err := json.Unmarshal(
		[]byte(prompt),
		&payload,
	); err != nil {
		t.Fatal(err)
	}

	if payload.TaskID != task.ID ||
		payload.Goal != task.Goal {
		t.Fatal("incorrect task prompt")
	}

	expected := map[string]DAGTaskResult{
		"read_config": dependency,
	}

	if !reflect.DeepEqual(
		payload.Dependencies,
		expected,
	) {
		t.Fatal("incorrect dependency results")
	}
}

func TestDAGTaskInvalidDependencyInput(t *testing.T) {
	task := DAGTask{
		ID:        "B",
		Goal:      "execute B",
		DependsOn: []string{"A"},
	}

	tests := []struct {
		name  string
		input graph.NodeInput
	}{
		{
			name:  "missing dependency",
			input: graph.NodeInput{},
		},
		{
			name: "unknown dependency",
			input: graph.NodeInput{
				"C": DAGTaskResult{TaskID: "C"},
			},
		},
		{
			name: "wrong output type",
			input: graph.NodeInput{
				"A": "invalid value",
			},
		},
		{
			name: "wrong task ID",
			input: graph.NodeInput{
				"A": DAGTaskResult{TaskID: "C"},
			},
		},
		{
			name: "unexpected extra dependency",
			input: graph.NodeInput{
				"A": DAGTaskResult{TaskID: "A"},
				"C": DAGTaskResult{TaskID: "C"},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := buildDAGTaskPrompt(
				task,
				tt.input,
			)

			if !errors.Is(err, ErrInvalidDAGTaskInput) {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestDAGTaskToolGate(t *testing.T) {
	gate := newToolGate(
		[]schema.ToolInfo{
			{
				Name:         "read_config",
				ParallelSafe: true,
			},
			{
				Name:         "unsafe_tool",
				ParallelSafe: false,
			},
		},
	)

	if gate == nil {
		t.Fatal("expected tool gate")
	}

	release, err := gate.acquire(
		context.Background(),
	)
	if err != nil {
		t.Fatal(err)
	}
	defer release()

	// 第一个批次持有执行权限时，
	// 第二个批次不能获得执行权限。
	ctx, cancel := context.WithTimeout(
		context.Background(),
		30*time.Millisecond,
	)
	defer cancel()

	_, err = gate.acquire(ctx)

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestDAGTaskToolGateRelease(t *testing.T) {
	gate := make(toolGate, 1)

	release, err := gate.acquire(
		context.Background(),
	)
	if err != nil {
		t.Fatal(err)
	}

	release()

	ctx, cancel := context.WithTimeout(
		context.Background(),
		time.Second,
	)
	defer cancel()

	nextRelease, err := gate.acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer nextRelease()
}

func TestDAGTaskToolGateAllSafe(t *testing.T) {
	gate := newToolGate(
		[]schema.ToolInfo{
			{
				Name:         "read_config",
				ParallelSafe: true,
			},
			{
				Name:         "read_log",
				ParallelSafe: true,
			},
		},
	)

	if gate != nil {
		t.Fatal("safe tools should not require a gate")
	}

	first, err := gate.acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer first()

	second, err := gate.acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer second()
}

func TestMergeDAGTaskRuns(t *testing.T) {
	parent := newDAGPlannerTestState(
		t,
		RunBudget{
			MaxModelCalls: 10,
			MaxToolCalls:  10,
		},
	)

	parent.result.Usage = schema.TokenUsage{
		InputTokens:  100,
		OutputTokens: 20,
	}

	parent.result.Steps = []StepRecord{
		{Index: 1},
	}

	taskRuns := []RunResult{
		{
			RunID: "dag-test-run",
			Usage: schema.TokenUsage{
				InputTokens:  200,
				OutputTokens: 40,
			},
			Steps: []StepRecord{
				{Index: 1, TaskID: "A"},
				{Index: 2, TaskID: "A"},
			},
		},
		{
			RunID:  "dag-test-run",
			Status: RunFailed,
			Usage: schema.TokenUsage{
				InputTokens:  300,
				OutputTokens: 60,
			},
			Steps: []StepRecord{
				{Index: 1, TaskID: "B"},
			},
		},
		{}, // 尚未执行的任务。
	}

	mergeDAGTaskRuns(parent, taskRuns)

	result := parent.Snapshot()

	if result.Usage.InputTokens != 600 ||
		result.Usage.OutputTokens != 120 {
		t.Fatalf("incorrect usage: %+v", result.Usage)
	}

	if len(result.Steps) != 4 {
		t.Fatal("incorrect step count")
	}

	expectedTaskIDs := []string{
		"", "A", "A", "B",
	}

	for i, step := range result.Steps {
		if step.Index != i+1 {
			t.Fatal("incorrect step index")
		}

		if step.TaskID != expectedTaskIDs[i] {
			t.Fatal("incorrect step TaskID")
		}
	}

	if len(result.History) != 2 {
		t.Fatal("child history was merged into parent")
	}
}
