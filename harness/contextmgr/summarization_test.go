package contextmgr

import (
	"errors"
	"math"
	"reflect"
	"strings"
	"testing"

	"hino/harness/token"
	"hino/schema"
)

func summaryBatch(ids ...string) []schema.Message {
	m := schema.AssistantMessage("")
	for _, id := range ids {
		m.ToolCalls = append(m.ToolCalls, schema.ToolCall{ID: id, Name: "read_log", Arguments: "{}"})
	}
	batch := []schema.Message{m}
	for _, id := range ids {
		batch = append(batch, schema.ToolMessage(schema.ToolResult{CallID: id, Name: "read_log", Content: "log " + id}))
	}
	return batch
}

func TestSummaryTrigger(t *testing.T) {
	m, err := NewManager(token.NewEstimator(), Budget{ContextWindow: 1024, ReservedOutput: 128, SafetyMargin: 64})
	if err != nil {
		t.Fatal(err)
	}
	c := SummarizationConfig{Enabled: true, TriggerRatio: .75, KeepRecent: 2, MaxOutputTokens: 128}
	req := schema.GenerateRequest{History: []schema.Message{schema.UserMessage("goal")}, MaxOutputTokens: 128}
	should, err := m.ShouldSummarize(req, c)
	if err != nil || should {
		t.Fatal(should, err)
	}
	// Tool definitions count towards the actual request budget too.
	req.ToolInfo = []schema.ToolInfo{{Name: "read_log", Description: strings.Repeat("x", 3000)}}
	should, err = m.ShouldSummarize(req, c)
	if err != nil || !should {
		t.Fatal(should, err)
	}
	c.Enabled = false
	should, err = m.ShouldSummarize(req, c)
	if err != nil || should {
		t.Fatal(should, err)
	}
	c.Enabled = true
	c.TriggerRatio = math.NaN()
	if !errors.Is(c.Validate(), ErrInvalidSummarizationConfig) {
		t.Fatal("invalid ratio accepted")
	}
}

func TestSummaryBoundariesAndRolling(t *testing.T) {
	h := []schema.Message{schema.SystemMessage("system"), schema.UserMessage("goal")}
	h = append(h, summaryBatch("A", "B")...)
	h = append(h, schema.UserMessage("current task"))
	h = append(h, summaryBatch("C")...)
	h = append(h, summaryBatch("D", "E")...)
	p, err := PlanSummary(h, false, 1)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(p.Ends, []int{5, 8}) {
		t.Fatalf("unexpected endpoints: %v", p.Ends)
	}
	next, err := p.ApplySummary(h, 8, "first summary")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(next[:2], h[:2]) || next[2].Role != schema.RoleAssistant || next[2].Content != SummaryPrefix+"first summary" || next[3].Content != "current task" || !reflect.DeepEqual(next[4:], h[8:]) {
		t.Fatalf("incorrect history: %+v", next)
	}
	next = append(next, summaryBatch("F")...)
	p, err = PlanSummary(next, true, 1)
	if err != nil {
		t.Fatal(err)
	}
	if p.Previous != "first summary" || len(p.Ends) != 1 {
		t.Fatalf("invalid rolling plan: %+v", p)
	}
	updated, err := p.ApplySummary(next, p.Ends[0], "second summary")
	if err != nil {
		t.Fatal(err)
	}
	if updated[2].Content != SummaryPrefix+"second summary" || updated[3].Content != "current task" || !reflect.DeepEqual(updated[4:], summaryBatch("F")) {
		t.Fatalf("incorrect rolling history: %+v", updated)
	}
}

func TestSummaryRejectsIncompleteToolBatch(t *testing.T) {
	h := append([]schema.Message{schema.UserMessage("goal")}, summaryBatch("A", "B")...)
	h = h[:len(h)-1]
	if _, err := PlanSummary(h, false, 1); !errors.Is(err, ErrInvalidHistory) {
		t.Fatal(err)
	}
	h = append(h, schema.ToolMessage(schema.ToolResult{CallID: "wrong"}))
	if _, err := PlanSummary(h, false, 1); !errors.Is(err, ErrInvalidHistory) {
		t.Fatal(err)
	}
}

func TestSummaryKeepsPendingUser(t *testing.T) {
	h := []schema.Message{schema.UserMessage("goal")}
	h = append(h, summaryBatch("A")...)
	h = append(h, schema.UserMessage("new task"))
	p, err := PlanSummary(h, false, 1)
	if err != nil || len(p.Ends) != 0 {
		t.Fatal(p, err)
	}
}
