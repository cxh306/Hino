package contextmgr

import (
	"reflect"
	"strings"
	"testing"

	"hino/harness/memory"
	"hino/harness/token"
	"hino/schema"
)

func TestWithMemoryPreservesToolProtocol(t *testing.T) {
	m, err := NewManager(token.NewEstimator(), Budget{ContextWindow: 4096, ReservedOutput: 64, SafetyMargin: 16})
	if err != nil {
		t.Fatal(err)
	}
	req := schema.GenerateRequest{History: []schema.Message{
		schema.SystemMessage("system"), schema.UserMessage("read server.json"),
		{Role: schema.RoleAssistant, ToolCalls: []schema.ToolCall{{ID: "call", Name: "read_config", Arguments: "{}"}}},
		schema.ToolMessage(schema.ToolResult{CallID: "call", Name: "read_config", Content: "port=8080"}),
	}}
	before := req.Clone()
	got, err := m.WithMemory(req, []memory.Note{{Key: "server.json", Content: "old reference"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.History) != len(req.History)+1 || got.History[1].Role != schema.RoleUser || !strings.HasPrefix(got.History[1].Content, MemoryPrefix) {
		t.Fatal("invalid memory placement")
	}
	if strings.Contains(got.History[0].Content, "old reference") || !reflect.DeepEqual(got.History[2:], req.History[1:]) || !reflect.DeepEqual(req, before) {
		t.Fatal("source request or tool protocol changed")
	}
	prepared, report, err := m.Prepare(got)
	if err != nil || report.RemovedMessages != 0 || !reflect.DeepEqual(prepared.History, got.History) {
		t.Fatalf("unexpected prepare: %+v %v", report, err)
	}
}

func TestWithMemoryFitsOrSkips(t *testing.T) {
	m, err := NewManager(token.NewEstimator(), Budget{ContextWindow: 256, ReservedOutput: 64, SafetyMargin: 16})
	if err != nil {
		t.Fatal(err)
	}
	req := schema.GenerateRequest{History: []schema.Message{schema.UserMessage("read server.json")}}
	notes := []memory.Note{{Key: "server.json", Content: "short note"}, {Key: "server", Content: strings.Repeat("中", 512)}}
	got, err := m.WithMemory(req, notes)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.History) != 3 || !strings.Contains(got.History[1].Content, "short note") || strings.Contains(got.History[1].Content, "中") {
		t.Fatal("did not drop lower priority oversized memory")
	}
	got, err = m.WithMemory(req, notes[1:])
	if err != nil || !reflect.DeepEqual(got, req) {
		t.Fatal("oversized memory not skipped", err)
	}
}
