package utils

import (
	"context"
	"hino/components/tool"
	"hino/schema"
	"testing"
)

func TestEinoFactorySignatures(t *testing.T) {
	var invoke func(*schema.ToolInfo, InvokeFunc[int, int], ...Option) tool.InvokableTool = NewTool[int, int]
	var stream func(*schema.ToolInfo, StreamFunc[int, int], ...Option) tool.StreamableTool = NewStreamTool[int, int]
	_ = stream
	f := invoke(&schema.ToolInfo{Name: "double_value"}, func(_ context.Context, v int) (int, error) { return 2 * v, nil })
	out, err := f.InvokableRun(context.Background(), "4")
	if err != nil || out != "8" {
		t.Fatalf("%q %v", out, err)
	}
	if f.(interface{ GetType() string }).GetType() != "DoubleValue" {
		t.Fatal("type mismatch")
	}
}
func TestCustomCodecs(t *testing.T) {
	f := NewTool(&schema.ToolInfo{Name: "codec"}, func(_ context.Context, v int) (int, error) { return v + 1, nil }, WithUnmarshalArguments(func(_ context.Context, _ string) (any, error) { return 5, nil }), WithMarshalOutput(func(_ context.Context, v any) (string, error) {
		if v.(int) != 6 {
			t.Fatal(v)
		}
		return "encoded", nil
	}))
	out, err := f.InvokableRun(context.Background(), "not JSON")
	if err != nil || out != "encoded" {
		t.Fatalf("%q %v", out, err)
	}
}
func TestDefaultDecodingDoesNotValidateSchema(t *testing.T) {
	f := NewTool(explicitInfo(), addHandler)
	out, err := f.InvokableRun(context.Background(), `{"a":2,"unknown":1}`)
	if err != nil || out != `{"sum":2}` {
		t.Fatalf("%q %v", out, err)
	}
}
