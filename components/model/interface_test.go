package model

import (
	"context"
	"errors"
	"io"
	"reflect"
	"testing"

	"hino/schema"
)

type contractModel struct {
	chunks    []*schema.Message
	streamErr error
}

var _ BaseChatModel = (*contractModel)(nil)

func (m *contractModel) Generate(
	ctx context.Context,
	input []*schema.Message,
	opts ...Option,
) (*schema.Message, error) {
	// TODO-01
	// Adapt Stream to Generate.
	sr, err := m.Stream(ctx, input, opts...)
	if err != nil {
		return nil, err
	}
	if err != nil {
		return nil, err
	}

	return schema.ConcatMessageStream(sr)
}

func (m *contractModel) Stream(
	ctx context.Context,
	input []*schema.Message,
	opts ...Option,
) (*schema.StreamReader[*schema.Message], error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if m.streamErr != nil {
		return nil, m.streamErr
	}

	return schema.StreamReaderFromArray(
		m.chunks,
	), nil
}

func newContractModel() *contractModel {
	return &contractModel{
		chunks: []*schema.Message{
			{
				Role:    schema.Assistant,
				Content: "Hello",
			},
			{
				Content: " World",
			},
			{
				ResponseMeta: &schema.ResponseMeta{
					FinishReason: "stop",
					Usage: &schema.TokenUsage{
						PromptTokens:     10,
						CompletionTokens: 2,
						TotalTokens:      12,
					},
				},
			},
		},
	}
}

func TestBaseChatModelGenerate(t *testing.T) {
	var m BaseChatModel = newContractModel()

	got, err := m.Generate(
		context.Background(),
		[]*schema.Message{
			{
				Role:    schema.User,
				Content: "Hello",
			},
		},
	)

	if err != nil {
		t.Fatal(err)
	}

	if got.Role != schema.Assistant ||
		got.Content != "Hello World" {
		t.Fatalf("unexpected message: %+v", got)
	}

	if got.ResponseMeta == nil ||
		got.ResponseMeta.FinishReason != "stop" ||
		got.ResponseMeta.Usage == nil ||
		got.ResponseMeta.Usage.CompletionTokens != 2 {
		t.Fatal("incorrect response metadata")
	}
}

func TestBaseChatModelStream(t *testing.T) {
	var m BaseChatModel = newContractModel()

	sr, err := m.Stream(
		context.Background(),
		nil,
	)

	if err != nil {
		t.Fatal(err)
	}

	defer sr.Close()

	first, err := sr.Recv()

	if err != nil ||
		first.Content != "Hello" {
		t.Fatalf("first = %+v, %v", first, err)
	}

	second, err := sr.Recv()

	if err != nil ||
		second.Content != " World" {
		t.Fatalf("second = %+v, %v", second, err)
	}

	third, err := sr.Recv()

	if err != nil ||
		third.ResponseMeta == nil {
		t.Fatalf("third = %+v, %v", third, err)
	}

	_, err = sr.Recv()

	if err != io.EOF {
		t.Fatalf("expected EOF, got %v", err)
	}
}

func TestBaseChatModelModeEquivalence(t *testing.T) {
	var m BaseChatModel = newContractModel()

	ctx := context.Background()

	input := []*schema.Message{
		{
			Role:    schema.User,
			Content: "Hello",
		},
	}

	generated, err := m.Generate(ctx, input)

	if err != nil {
		t.Fatal(err)
	}

	sr, err := m.Stream(ctx, input)

	if err != nil {
		t.Fatal(err)
	}

	streamed, err := schema.ConcatMessageStream(sr)

	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(generated, streamed) {
		t.Fatalf(
			"generate = %+v, stream = %+v",
			generated,
			streamed,
		)
	}
}

func TestBaseChatModelStreamError(t *testing.T) {
	expected := errors.New("model request failed")

	var m BaseChatModel = &contractModel{
		streamErr: expected,
	}

	ctx := context.Background()

	got, err := m.Generate(ctx, nil)

	if got != nil || !errors.Is(err, expected) {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestBaseChatModelCanceledContext(t *testing.T) {
	var m BaseChatModel = newContractModel()

	ctx, cancel := context.WithCancel(
		context.Background(),
	)

	cancel()

	got, err := m.Generate(ctx, nil)

	if got != nil ||
		!errors.Is(err, context.Canceled) {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestBaseChatModelConcatError(t *testing.T) {
	var m BaseChatModel = &contractModel{
		chunks: []*schema.Message{
			{Role: schema.Assistant},
			{Role: schema.User},
		},
	}

	got, err := m.Generate(
		context.Background(),
		nil,
	)

	if got != nil || err == nil {
		t.Fatal("expected concat error")
	}
}
