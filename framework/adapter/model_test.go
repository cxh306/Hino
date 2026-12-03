package adapter

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"hino/components/model"
	"hino/schema"
)

type mockModel func(
	ctx context.Context,
	request schema.GenerateRequest,
) (*schema.GenerateResponse, error)

func (m mockModel) Generate(
	ctx context.Context,
	request schema.GenerateRequest,
) (*schema.GenerateResponse, error) {
	return m(ctx, request)
}

var _ model.ChatModel = mockModel(nil)

func TestAdaptChatModel(t *testing.T) {
	expected := &schema.GenerateResponse{
		Message:      schema.AssistantMessage("Hello"),
		FinishReason: schema.FinishStop,
	}

	chatModel := mockModel(
		func(
			ctx context.Context,
			request schema.GenerateRequest,
		) (*schema.GenerateResponse, error) {
			return expected, nil
		},
	)

	component := AdaptChatModel(chatModel)

	response, err := component.Invoke(
		context.Background(),
		schema.GenerateRequest{},
	)
	if err != nil {
		t.Fatal(err)
	}

	if response != expected {
		t.Fatal("response was modified")
	}
}

func TestAdaptChatModelError(t *testing.T) {
	expectedErr := errors.New("model execution failed")

	chatModel := mockModel(
		func(
			ctx context.Context,
			request schema.GenerateRequest,
		) (*schema.GenerateResponse, error) {
			return nil, expectedErr
		},
	)

	component := AdaptChatModel(chatModel)

	_, err := component.Invoke(
		context.Background(),
		schema.GenerateRequest{},
	)

	if !errors.Is(err, expectedErr) {
		t.Fatalf("want %v, got %v", expectedErr, err)
	}
}

func TestAdaptChatModelContext(t *testing.T) {
	ctx, cancel := context.WithCancel(
		context.Background(),
	)
	defer cancel()

	called := false

	chatModel := mockModel(
		func(
			received context.Context,
			request schema.GenerateRequest,
		) (*schema.GenerateResponse, error) {
			called = true

			if received != ctx {
				t.Error("context was not preserved")
			}

			return nil, received.Err()
		},
	)

	component := AdaptChatModel(chatModel)

	cancel()

	_, err := component.Invoke(
		ctx,
		schema.GenerateRequest{},
	)

	if !called {
		t.Fatal("model was not called")
	}

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("want context.Canceled, got %v", err)
	}
}

func TestAdaptChatModelRequest(t *testing.T) {
	expected := schema.GenerateRequest{
		History: []schema.Message{
			schema.UserMessage("Check port 8080"),
		},
		MaxOutputTokens: 1024,
		Temperature:     0.5,
	}

	called := false

	chatModel := mockModel(
		func(
			ctx context.Context,
			request schema.GenerateRequest,
		) (*schema.GenerateResponse, error) {
			called = true

			if !reflect.DeepEqual(request, expected) {
				t.Errorf(
					"want %+v, got %+v",
					expected,
					request,
				)
			}

			return &schema.GenerateResponse{
				Message:      schema.AssistantMessage("OK"),
				FinishReason: schema.FinishStop,
			}, nil
		},
	)

	component := AdaptChatModel(chatModel)

	_, err := component.Invoke(
		context.Background(),
		expected,
	)
	if err != nil {
		t.Fatal(err)
	}

	if !called {
		t.Fatal("model was not called")
	}
}
