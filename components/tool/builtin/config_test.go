package builtin

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"hino/components/structured"
)

func TestReadConfig(t *testing.T) {
	root := t.TempDir()

	content := "server:\n  port: 8090\n"

	writeTestFile(
		t, root, "server.yaml", []byte(content),
	)

	configTool, err := NewReadConfigTool(
		structured.NewSchemaRegistry(),
		root,
	)
	if err != nil {
		t.Fatal(err)
	}

	raw, err := configTool.InvokableRun(
		context.Background(),
		`{"path":"server.yaml"}`,
	)
	if err != nil {
		t.Fatal(err)
	}

	var got ReadConfigOutput

	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatal(err)
	}

	if got.Path != "server.yaml" ||
		got.Content != content {
		t.Fatalf("unexpected result: %+v", got)
	}
}

func TestReadConfigTooLarge(t *testing.T) {
	root := t.TempDir()

	writeTestFile(
		t,
		root,
		"large.yaml",
		[]byte(strings.Repeat("x", maxConfigBytes+1)),
	)

	configTool, err := NewReadConfigTool(
		structured.NewSchemaRegistry(),
		root,
	)
	if err != nil {
		t.Fatal(err)
	}

	_, err = configTool.InvokableRun(
		context.Background(),
		`{"path":"large.yaml"}`,
	)

	if !errors.Is(err, ErrFileTooLarge) {
		t.Fatalf("unexpected error: %v", err)
	}
}
