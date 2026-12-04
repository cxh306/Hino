package provider

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"

	"hino/components/model"
)

var (
	ErrInvalidProviderName = errors.New("invalid provider name")
	ErrNilProvider         = errors.New("provider is nil")
	ErrDuplicateProvider   = errors.New("provider already registered")
	ErrUnknownProvider     = errors.New("unknown provider")
	ErrNilModel            = errors.New("provider returned nil model")
)

type Factory struct {
	mu        sync.RWMutex
	providers map[string]Provider
}

func NewFactory() *Factory {
	return &Factory{
		providers: make(map[string]Provider),
	}
}

func (f *Factory) Register(name string, provider Provider) error {
	name = strings.TrimSpace(name)

	if name == "" {
		return ErrInvalidProviderName
	}

	if provider == nil {
		return ErrNilProvider
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	if _, exists := f.providers[name]; exists {
		return fmt.Errorf("%w: %q", ErrDuplicateProvider, name)
	}

	if f.providers == nil {
		f.providers = make(map[string]Provider)
	}

	f.providers[name] = provider

	return nil
}

func (f *Factory) Create(config Config) (model.ChatModel, error) {
	name := strings.TrimSpace(config.Provider)
	if name == "" {
		return nil, ErrInvalidProviderName
	}

	f.mu.RLock()
	provider, ok := f.providers[name]
	f.mu.RUnlock()

	if !ok {
		return nil, fmt.Errorf("%w: %q", ErrUnknownProvider, name)
	}

	chatModel, err := provider(config)
	if err != nil {
		return nil, err
	}

	if chatModel == nil {
		return nil, fmt.Errorf("%w: %q", ErrNilModel, name)
	}

	return chatModel, nil
}

func (f *Factory) Names() []string {
	f.mu.RLock()

	names := make([]string, 0, len(f.providers))
	for name := range f.providers {
		names = append(names, name)
	}

	f.mu.RUnlock()

	sort.Strings(names)

	return names
}
