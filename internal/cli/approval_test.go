package cli

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"hino/schema"
)

func TestReadApproval(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  bool
	}{{"y\n", true}, {"Y\n", true}, {"n\n", false}, {"\n", false}, {"yes\n", false}, {"y", false}, {"", false}} {
		var prompt bytes.Buffer
		ok, _ := readApproval(context.Background(), strings.NewReader(tc.input), &prompt, schema.ToolInfo{Capability: schema.CapabilityWrite}, schema.ToolCall{Name: "edit_file", Arguments: "\x1b[31m"})
		if ok != tc.want || strings.Contains(prompt.String(), "\x1b") || !strings.Contains(prompt.String(), `\x1b`) {
			t.Fatal(tc, ok, prompt.String())
		}
	}
	var prompt bytes.Buffer
	ok, err := readApproval(context.Background(), strings.NewReader("y\n"), &prompt, schema.ToolInfo{}, schema.ToolCall{Name: "mcp_x", Arguments: strings.Repeat("a", 4097)})
	if ok || err == nil || prompt.Len() != 0 {
		t.Fatal(ok, err, prompt.String())
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	ok, err = readApproval(ctx, strings.NewReader("y\n"), &prompt, schema.ToolInfo{}, schema.ToolCall{})
	if ok || err == nil {
		t.Fatal(ok, err)
	}
}
