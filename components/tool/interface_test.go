package tool

import (
	"context"
	"errors"
	"io"
	"testing"

	"hino/schema"
)

type metadataTool struct {
	err error
}

func (t *metadataTool) Info(
	ctx context.Context,
) (*schema.ToolInfo, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if t.err != nil {
		return nil, t.err
	}

	return &schema.ToolInfo{
		Name: "metadata",
		Desc: "metadata only",
	}, nil
}

type streamContractTool struct {
	metadataTool
}

func (t *streamContractTool) StreamableRun(
	ctx context.Context,
	argumentsInJSON string,
	opts ...Option,
) (*schema.StreamReader[string], error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	return schema.StreamReaderFromArray(
		[]string{"A", "B", "C"},
	), nil
}

type invokeContractTool struct {
	info *schema.ToolInfo
	err  error
}

func (t *invokeContractTool) Info(
	ctx context.Context,
) (*schema.ToolInfo, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	return t.info, t.err
}

func (t *invokeContractTool) InvokableRun(
	ctx context.Context,
	argumentsInJSON string,
	opts ...Option,
) (string, error) {
	return argumentsInJSON, ctx.Err()
}

var (
	_ BaseTool       = (*metadataTool)(nil)
	_ StreamableTool = (*streamContractTool)(nil)
	_ InvokableTool  = (*invokeContractTool)(nil)
)

func TestMetadataOnlyTool(t *testing.T) {
	var base BaseTool = &metadataTool{}

	info, err := base.Info(context.Background())

	if err != nil || info.Name != "metadata" {
		t.Fatalf("got %+v, %v", info, err)
	}

	if _, ok := base.(InvokableTool); ok {
		t.Fatal("unexpected invoke capability")
	}

	if _, ok := base.(StreamableTool); ok {
		t.Fatal("unexpected stream capability")
	}
}

func TestStreamableToolContract(t *testing.T) {
	var base BaseTool = &streamContractTool{}

	streamable, ok := base.(StreamableTool)

	if !ok {
		t.Fatal("missing stream capability")
	}

	if _, ok := base.(InvokableTool); ok {
		t.Fatal("unexpected invoke capability")
	}

	sr, err := streamable.StreamableRun(
		context.Background(), `{}`,
	)

	if err != nil {
		t.Fatal(err)
	}

	defer sr.Close()

	for _, want := range []string{"A", "B", "C"} {
		got, err := sr.Recv()

		if err != nil || got != want {
			t.Fatalf("got %q, %v", got, err)
		}
	}

	if _, err := sr.Recv(); err != io.EOF {
		t.Fatalf("expected EOF, got %v", err)
	}
}

func TestRegistryMetadataError(t *testing.T) {
	expected := errors.New("metadata failed")

	registry := NewRegistry()

	err := registry.Register(
		context.Background(),
		&invokeContractTool{err: expected},
	)

	if !errors.Is(err, expected) {
		t.Fatalf("got %v", err)
	}

	if registry.Len() != 0 {
		t.Fatal("invalid tool was registered")
	}
}

func TestRegistryNilMetadata(t *testing.T) {
	registry := NewRegistry()

	err := registry.Register(
		context.Background(),
		&invokeContractTool{},
	)

	if !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("got %v", err)
	}

	if registry.Len() != 0 {
		t.Fatal("invalid tool was registered")
	}
}

func TestRegistryInfosMetadataError(t *testing.T) {
	registry := NewRegistry()

	tool := &invokeContractTool{
		info: &schema.ToolInfo{
			Name: "query",
		},
	}

	ctx := context.Background()

	if err := registry.Register(ctx, tool); err != nil {
		t.Fatal(err)
	}

	expected := errors.New("metadata unavailable")

	tool.err = expected

	infos, err := registry.Infos(ctx)

	if infos != nil ||
		!errors.Is(err, expected) {
		t.Fatalf("got %+v, %v", infos, err)
	}
}

func TestRegistryCanceled(t *testing.T) {
	registry := NewRegistry()

	ctx, cancel := context.WithCancel(
		context.Background(),
	)
	cancel()

	err := registry.Register(
		ctx,
		&invokeContractTool{
			info: &schema.ToolInfo{Name: "query"},
		},
	)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v", err)
	}

	infos, err := registry.Infos(ctx)

	if infos != nil ||
		!errors.Is(err, context.Canceled) {
		t.Fatalf("got %+v, %v", infos, err)
	}
}
