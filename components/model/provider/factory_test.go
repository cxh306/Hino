package provider

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sync"
	"testing"
	"time"

	"hino/components/model"
	"hino/schema"
)

type mockModel struct {
	answer string
}

var _ model.ChatModel = (*mockModel)(nil)

func (m *mockModel) Generate(
	ctx context.Context,
	request schema.GenerateRequest,
) (*schema.GenerateResponse, error) {
	return &schema.GenerateResponse{
		Message:      schema.AssistantMessage(m.answer),
		FinishReason: schema.FinishStop,
	}, nil
}

func mockProvider(config Config) (model.ChatModel, error) {
	return &mockModel{
		answer: config.Model,
	}, nil
}

func TestFactoryRegister(t *testing.T) {
	factory := NewFactory()

	if err := factory.Register("mock", mockProvider); err != nil {
		t.Fatal(err)
	}

	expected := []string{"mock"}

	if !reflect.DeepEqual(factory.Names(), expected) {
		t.Fatalf("want %v, got %v", expected, factory.Names())
	}
}

func TestFactoryDuplicate(t *testing.T) {
	factory := NewFactory()

	if err := factory.Register("mock", mockProvider); err != nil {
		t.Fatal(err)
	}

	err := factory.Register(
		"mock",
		func(config Config) (model.ChatModel, error) {
			return &mockModel{answer: "replacement"}, nil
		},
	)

	if !errors.Is(err, ErrDuplicateProvider) {
		t.Fatalf("want ErrDuplicateProvider, got %v", err)
	}

	chatModel, err := factory.Create(Config{
		Provider: "mock",
		Model:    "original",
	})
	if err != nil {
		t.Fatal(err)
	}

	response, err := chatModel.Generate(
		context.Background(),
		schema.GenerateRequest{},
	)
	if err != nil {
		t.Fatal(err)
	}

	if response.Message.Content != "original" {
		t.Fatal("original provider was replaced")
	}
}

func TestFactoryInvalidProvider(t *testing.T) {
	tests := []struct {
		name     string
		provider Provider
		wantErr  error
	}{
		{
			name:     "",
			provider: mockProvider,
			wantErr:  ErrInvalidProviderName,
		},
		{
			name:     "   ",
			provider: mockProvider,
			wantErr:  ErrInvalidProviderName,
		},
		{
			name:     "\t\n",
			provider: mockProvider,
			wantErr:  ErrInvalidProviderName,
		},
		{
			name:     "mock",
			provider: nil,
			wantErr:  ErrNilProvider,
		},
	}

	for i, tt := range tests {
		t.Run(fmt.Sprintf("case_%d", i), func(t *testing.T) {
			factory := NewFactory()

			err := factory.Register(tt.name, tt.provider)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("want %v, got %v", tt.wantErr, err)
			}

			if len(factory.Names()) != 0 {
				t.Fatal("invalid provider should not be registered")
			}
		})
	}
}

func TestFactoryCreate(t *testing.T) {
	factory := NewFactory()

	expected := &mockModel{
		answer: "Hello",
	}

	err := factory.Register(
		"mock",
		func(config Config) (model.ChatModel, error) {
			return expected, nil
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	chatModel, err := factory.Create(Config{
		Provider: "mock",
		Model:    "mock-model",
	})
	if err != nil {
		t.Fatal(err)
	}

	if chatModel != expected {
		t.Fatal("factory returned a different model")
	}

	response, err := chatModel.Generate(
		context.Background(),
		schema.GenerateRequest{},
	)
	if err != nil {
		t.Fatal(err)
	}

	if response.Message.Content != "Hello" {
		t.Fatalf("unexpected response: %+v", response)
	}
}

func TestFactoryCreateConfig(t *testing.T) {
	factory := NewFactory()

	expected := Config{
		Provider: "mock",
		Model:    "mock-model",
		BaseURL:  "http://localhost:8080/v1",
		APIKey:   "test-key",
		Timeout:  30 * time.Second,
	}

	var received Config

	err := factory.Register(
		"mock",
		func(config Config) (model.ChatModel, error) {
			received = config

			return &mockModel{
				answer: "OK",
			}, nil
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	_, err = factory.Create(expected)
	if err != nil {
		t.Fatal(err)
	}

	if received != expected {
		t.Fatalf("want %+v, got %+v", expected, received)
	}
}

func TestFactoryUnknownProvider(t *testing.T) {
	factory := NewFactory()

	chatModel, err := factory.Create(Config{
		Provider: "unknown",
		Model:    "mock-model",
	})

	if !errors.Is(err, ErrUnknownProvider) {
		t.Fatalf("want ErrUnknownProvider, got %v", err)
	}

	if chatModel != nil {
		t.Fatal("expected nil model")
	}
}

func TestFactoryEmptyProvider(t *testing.T) {
	factory := NewFactory()

	chatModel, err := factory.Create(Config{
		Provider: "   ",
		Model:    "mock-model",
	})

	if !errors.Is(err, ErrInvalidProviderName) {
		t.Fatalf("want ErrInvalidProviderName, got %v", err)
	}

	if chatModel != nil {
		t.Fatal("expected nil model")
	}
}

func TestFactoryProviderError(t *testing.T) {
	factory := NewFactory()

	expectedErr := errors.New("failed to create model")

	err := factory.Register(
		"mock",
		func(config Config) (model.ChatModel, error) {
			return nil, expectedErr
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	chatModel, err := factory.Create(Config{
		Provider: "mock",
		Model:    "mock-model",
	})

	if !errors.Is(err, expectedErr) {
		t.Fatalf("want %v, got %v", expectedErr, err)
	}

	if chatModel != nil {
		t.Fatal("expected nil model")
	}
}

func TestFactoryNilModel(t *testing.T) {
	factory := NewFactory()

	err := factory.Register(
		"mock",
		func(config Config) (model.ChatModel, error) {
			return nil, nil
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	chatModel, err := factory.Create(Config{
		Provider: "mock",
		Model:    "mock-model",
	})

	if !errors.Is(err, ErrNilModel) {
		t.Fatalf("want ErrNilModel, got %v", err)
	}

	if chatModel != nil {
		t.Fatal("expected nil model")
	}
}

func TestFactoryNames(t *testing.T) {
	factory := NewFactory()

	for _, name := range []string{
		"openai",
		"ollama",
		"anthropic",
		"gemini",
	} {
		if err := factory.Register(name, mockProvider); err != nil {
			t.Fatal(err)
		}
	}

	expected := []string{
		"anthropic",
		"gemini",
		"ollama",
		"openai",
	}

	names := factory.Names()

	if !reflect.DeepEqual(names, expected) {
		t.Fatalf("want %v, got %v", expected, names)
	}

	// 修改返回的 Slice 不应影响注册表。
	names[0] = "modified"

	if !reflect.DeepEqual(factory.Names(), expected) {
		t.Fatal("factory names were modified")
	}
}

func TestFactoryTrimProviderName(t *testing.T) {
	factory := NewFactory()

	if err := factory.Register(" mock ", mockProvider); err != nil {
		t.Fatal(err)
	}

	if err := factory.Register("mock", mockProvider); !errors.Is(
		err,
		ErrDuplicateProvider,
	) {
		t.Fatalf("want ErrDuplicateProvider, got %v", err)
	}

	chatModel, err := factory.Create(Config{
		Provider: " mock ",
		Model:    "mock-model",
	})
	if err != nil {
		t.Fatal(err)
	}

	if chatModel == nil {
		t.Fatal("expected non-nil model")
	}

	expected := []string{"mock"}

	if !reflect.DeepEqual(factory.Names(), expected) {
		t.Fatalf("want %v, got %v", expected, factory.Names())
	}
}

func TestFactoryConcurrent(t *testing.T) {
	factory := NewFactory()

	const count = 100

	var wg sync.WaitGroup

	for i := 0; i < count; i++ {
		wg.Add(1)

		go func(index int) {
			defer wg.Done()

			name := fmt.Sprintf("provider-%d", index)

			if err := factory.Register(name, mockProvider); err != nil {
				t.Errorf("register %s: %v", name, err)
				return
			}

			chatModel, err := factory.Create(Config{
				Provider: name,
				Model:    name,
			})
			if err != nil {
				t.Errorf("create %s: %v", name, err)
				return
			}

			response, err := chatModel.Generate(
				context.Background(),
				schema.GenerateRequest{},
			)
			if err != nil {
				t.Errorf("generate %s: %v", name, err)
				return
			}

			if response.Message.Content != name {
				t.Errorf(
					"want %q, got %q",
					name,
					response.Message.Content,
				)
			}

			factory.Names()
		}(i)
	}

	wg.Wait()

	names := factory.Names()

	if len(names) != count {
		t.Fatalf("want %d providers, got %d", count, len(names))
	}
}

func TestFactoryConcurrentDuplicate(t *testing.T) {
	factory := NewFactory()

	const count = 20

	results := make(chan error, count)

	var wg sync.WaitGroup

	for i := 0; i < count; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			results <- factory.Register("mock", mockProvider)
		}()
	}

	wg.Wait()
	close(results)

	successes := 0
	duplicates := 0

	for err := range results {
		switch {
		case err == nil:
			successes++

		case errors.Is(err, ErrDuplicateProvider):
			duplicates++

		default:
			t.Fatalf("unexpected error: %v", err)
		}
	}

	if successes != 1 {
		t.Fatalf("want 1 success, got %d", successes)
	}

	if duplicates != count-1 {
		t.Fatalf("want %d duplicates, got %d", count-1, duplicates)
	}
}

func TestFactoryProviderWithoutLock(t *testing.T) {
	factory := NewFactory()

	err := factory.Register(
		"primary",
		func(config Config) (model.ChatModel, error) {
			// Provider 执行期间可以再次访问 Factory。
			if err := factory.Register("secondary", mockProvider); err != nil {
				return nil, err
			}

			return factory.Create(Config{
				Provider: "secondary",
				Model:    config.Model,
			})
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)

	go func() {
		_, err := factory.Create(Config{
			Provider: "primary",
			Model:    "mock-model",
		})

		done <- err
	}()

	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}

	case <-time.After(3 * time.Second):
		t.Fatal("provider creation blocked by factory lock")
	}
}

func TestFactoryDoesNotCacheModels(t *testing.T) {
	factory := NewFactory()

	calls := 0

	err := factory.Register(
		"mock",
		func(config Config) (model.ChatModel, error) {
			calls++

			return &mockModel{
				answer: fmt.Sprintf("model-%d", calls),
			}, nil
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	config := Config{
		Provider: "mock",
		Model:    "mock-model",
	}

	first, err := factory.Create(config)
	if err != nil {
		t.Fatal(err)
	}

	second, err := factory.Create(config)
	if err != nil {
		t.Fatal(err)
	}

	if first == second {
		t.Fatal("factory should not cache model instances")
	}

	if calls != 2 {
		t.Fatalf("want 2 provider calls, got %d", calls)
	}
}

func TestNewBuiltinFactory(t *testing.T) {
	factory, err := NewBuiltinFactory()
	if err != nil {
		t.Fatal(err)
	}

	expected := []string{
		"ollama",
		"openai",
	}

	if !reflect.DeepEqual(factory.Names(), expected) {
		t.Fatalf("want %v, got %v", expected, factory.Names())
	}
}
