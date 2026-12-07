package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"testing"

	"hino/harness/memory"
)

func TestMemoryCLI(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	var out bytes.Buffer
	if err := Run(ctx, []string{"memory", "put", "--dir", dir, "--key", "server.json", "check current port"}, io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	if err := Run(ctx, []string{"memory", "search", "--dir", dir, "Read SERVER.JSON"}, &out, io.Discard); err != nil {
		t.Fatal(err)
	}
	var notes []memory.Note
	if err := json.Unmarshal(out.Bytes(), &notes); err != nil || len(notes) != 1 || notes[0].Content != "check current port" {
		t.Fatalf("unexpected result %q %v", out.String(), err)
	}
	if err := Run(ctx, []string{"memory", "delete", "--dir", dir, "--key", "server.json"}, io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := Run(ctx, []string{"memory", "search", "--dir", dir, "server.json"}, &out, io.Discard); err != nil || out.String() != "[]\n" {
		t.Fatalf("delete failed: %q %v", out.String(), err)
	}
}

func TestMemoryCLIConfig(t *testing.T) {
	c, err := ParseConfig([]string{"--model", "test-model", "--memory-dir", ".hino/memory/demo", "diagnose"})
	if err != nil || c.MemoryDir != ".hino/memory/demo" {
		t.Fatalf("memory config: %+v %v", c, err)
	}
	c, err = ParseConfig([]string{"--model", "test-model", "diagnose"})
	if err != nil || c.MemoryDir != "" {
		t.Fatal("memory must be disabled by default", err)
	}
	if _, err := ParseConfig([]string{"--model", "test-model", "--memory-dir", " ", "diagnose"}); err == nil {
		t.Fatal("blank directory accepted")
	}
}
