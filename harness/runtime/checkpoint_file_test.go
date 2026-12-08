package runtime

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"hino/harness/contextmgr"
	"hino/schema"
)

func testCheckpointDocument() checkpointDocument {
	call := schema.ToolCall{ID: "call-1", Name: "read_config", Arguments: `{"path":"server.json"}`}
	assistant := schema.AssistantMessage("")
	assistant.ToolCalls = []schema.ToolCall{call}
	result := schema.ToolResult{CallID: call.ID, Name: call.Name, Content: "port 8080"}
	return checkpointDocument{Version: 1, Phase: checkpointReady, Goal: "check port", Budget: RunBudget{MaxModelCalls: 3, MaxToolCalls: 2}, Result: RunResult{
		RunID: "run-1", Status: RunRunning, StartedAt: time.Now(), ModelCalls: 1, ToolCalls: 1,
		History: []schema.Message{schema.SystemMessage("system"), schema.UserMessage("check port"), assistant, schema.ToolMessage(result)},
		Steps:   []StepRecord{{Index: 1, Message: assistant, FinishReason: schema.FinishToolCalls, ToolResults: []schema.ToolResult{result}}},
	}}
}

func TestCheckpointFileRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "checkpoints", "run.json")
	f, err := OpenCheckpointFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.requireNew(); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenCheckpointFile(path); !errors.Is(err, ErrCheckpointBusy) {
		t.Fatalf("lock: %v", err)
	}
	want := testCheckpointDocument()
	if err := f.save(want); err != nil {
		t.Fatal(err)
	}
	if err := f.requireNew(); !errors.Is(err, ErrCheckpointExists) {
		t.Fatalf("new: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	f, err = OpenCheckpointFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	got, err := f.load()
	if err != nil {
		t.Fatal(err)
	}
	if err := validateCheckpoint(got, want.Budget, "system"); err != nil {
		t.Fatal(err)
	}
	if got.Result.RunID != want.Result.RunID || got.Result.ModelCalls != 1 || got.Result.ToolCalls != 1 || got.Result.History[3].Content != "port 8080" {
		t.Fatalf("restored %+v", got.Result)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm()&0077 != 0 {
		t.Fatalf("file permissions: %v", err)
	}
	// Size validation is before rename; the previous checkpoint remains usable.
	oversized := want
	oversized.Goal = strings.Repeat("x", MaxCheckpointBytes)
	if err := f.save(oversized); err == nil {
		t.Fatal("accepted oversized snapshot")
	}
	got, err = f.load()
	if err != nil || got.Goal != want.Goal {
		t.Fatalf("old snapshot lost: %v", err)
	}
}

func TestCheckpointFileInvalid(t *testing.T) {
	for _, raw := range []string{`{}`, `{"version":2,"phase":"ready"}`, `{"version":1,"phase":"unknown"}`, `{"version":1,"phase":"ready"} {}`, `{"version":1,"phase":"ready","unexpected":1}`} {
		path := filepath.Join(t.TempDir(), "run.json")
		if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
		f, err := OpenCheckpointFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.load(); !errors.Is(err, ErrInvalidCheckpoint) {
			t.Errorf("accepted %q: %v", raw, err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
	}
	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	if err := os.WriteFile(target, []byte("untouched"), 0600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "link.json")
	if err := os.Symlink(target, path); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	f, err := OpenCheckpointFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.load(); !errors.Is(err, ErrInvalidCheckpoint) {
		t.Fatalf("symlink load: %v", err)
	}
	if err := f.save(testCheckpointDocument()); !errors.Is(err, ErrInvalidCheckpoint) {
		t.Fatalf("symlink save: %v", err)
	}
	raw, err := os.ReadFile(target)
	if err != nil || string(raw) != "untouched" {
		t.Fatalf("target modified: %s %v", raw, err)
	}
}

func TestCheckpointValidation(t *testing.T) {
	for _, mutate := range []func(*checkpointDocument){
		func(d *checkpointDocument) { d.Result.History = d.Result.History[:3] }, // incomplete batch
		func(d *checkpointDocument) { d.Result.ToolCalls = 0 },
		func(d *checkpointDocument) { d.Result.ModelCalls = 4 },
		func(d *checkpointDocument) { d.Result.ArtifactDir = "/elsewhere" },
		func(d *checkpointDocument) { d.Result.History[0].Content = "changed system" },
		func(d *checkpointDocument) { d.Result.History[1].Content = "changed goal" },
		func(d *checkpointDocument) { d.Result.Steps[0].ToolResults[0].CallID = "wrong" },
		func(d *checkpointDocument) { d.Result.Steps[0].ToolResults[0].OutcomeUnknown = true },
		func(d *checkpointDocument) { d.Result.Status = RunSucceeded },
		func(d *checkpointDocument) { d.HasSummary = true },
		func(d *checkpointDocument) { d.Phase = checkpointCompleted },
	} {
		doc := testCheckpointDocument()
		mutate(&doc)
		if err := validateCheckpoint(doc, doc.Budget, "system"); !errors.Is(err, ErrInvalidCheckpoint) {
			t.Fatalf("accepted malformed snapshot: %v", err)
		}
	}
	doc := testCheckpointDocument()
	if err := validateCheckpoint(doc, RunBudget{MaxModelCalls: 10, MaxToolCalls: 10}, "system"); !errors.Is(err, ErrInvalidCheckpoint) {
		t.Fatalf("changed budget accepted: %v", err)
	}
}

func TestCheckpointValidationSummaryAndCompleted(t *testing.T) {
	doc := testCheckpointDocument()
	doc.HasSummary = true
	doc.Result.History = []schema.Message{
		doc.Result.History[0], doc.Result.History[1],
		schema.AssistantMessage(contextmgr.SummaryPrefix + "historical observations"),
		doc.Result.History[2], doc.Result.History[3],
	}
	if err := validateCheckpoint(doc, doc.Budget, "system"); err != nil {
		t.Fatalf("summary: %v", err)
	}
	doc.Phase = checkpointCompleted
	doc.Result.Status = RunSucceeded
	doc.Result.Answer = "answer"
	doc.Result.FinishedAt = time.Now()
	doc.Result.History = append(doc.Result.History, schema.AssistantMessage("answer"))
	doc.Result.ModelCalls++
	doc.Result.Steps = append(doc.Result.Steps, StepRecord{Index: 2, Message: schema.AssistantMessage("answer"), FinishReason: schema.FinishStop})
	if err := validateCheckpoint(doc, doc.Budget, "system"); err != nil {
		t.Fatalf("completed: %v", err)
	}
}
