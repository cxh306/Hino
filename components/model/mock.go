package model

import (
	"context"
	"errors"
	"slices"
	"sync"

	"hino/schema"
)

var (
	ErrMockExhausted = errors.New(
		"mock responses exhausted",
	)

	ErrInvalidMockStep = errors.New(
		"invalid mock step: expected exactly one of chunks or error",
	)
)

type MockStep struct {
	Chunks []*schema.Message
	Err    error
}
type MockRequest struct {
	Input          []*schema.Message
	Options        *Options
	ResponseFormat *schema.ResponseFormat
}
type mockChatState struct {
	mu       sync.Mutex
	index    int
	steps    []MockStep
	requests []MockRequest
}
type MockModel struct {
	state     *mockChatState
	modelName string
	tools     []*schema.ToolInfo
}

var _ ToolCallingChatModel = (*MockModel)(nil)

func NewMockModel(steps ...MockStep) *MockModel {
	copied := make([]MockStep, len(steps))
	for i, s := range steps {
		copied[i] = MockStep{cloneMockMessages(s.Chunks), s.Err}
	}
	return &MockModel{state: &mockChatState{steps: copied}, modelName: "mock"}
}
func (m *MockModel) WithTools(tools []*schema.ToolInfo) (ToolCallingChatModel, error) {
	return &MockModel{state: m.state, modelName: m.modelName, tools: cloneMockTools(tools)}, nil
}
func (m *MockModel) Generate(ctx context.Context, input []*schema.Message, opts ...Option) (*schema.Message, error) {
	sr, err := m.Stream(ctx, input, opts...)
	if err != nil {
		return nil, err
	}
	return schema.ConcatMessageStream(sr)
}
func (m *MockModel) Stream(ctx context.Context, input []*schema.Message, opts ...Option) (*schema.StreamReader[*schema.Message], error) {
	chunks, err := m.next(ctx, input, opts...)
	if err != nil {
		return nil, err
	}
	return schema.StreamReaderFromArray(chunks), nil
}
func (m *MockModel) next(ctx context.Context, input []*schema.Message, opts ...Option) ([]*schema.Message, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	request := MockRequest{Input: cloneMockMessages(input), Options: m.resolveOptions(opts...), ResponseFormat: ResolveResponseFormat(opts...)}
	s := m.state
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.requests = append(s.requests, request)
	if s.index >= len(s.steps) {
		return nil, ErrMockExhausted
	}
	step := s.steps[s.index]
	s.index++
	if (step.Chunks == nil) == (step.Err == nil) {
		return nil, ErrInvalidMockStep
	}
	if step.Err != nil {
		return nil, step.Err
	}
	return cloneMockMessages(step.Chunks), nil
}
func (m *MockModel) resolveOptions(opts ...Option) *Options {
	name := m.modelName
	return cloneMockOptions(GetCommonOptions(&Options{Model: &name, Tools: cloneMockTools(m.tools)}, opts...))
}
func (m *MockModel) CallCount() int {
	s := m.state
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.requests)
}
func (m *MockModel) Requests() []MockRequest {
	s := m.state
	s.mu.Lock()
	defer s.mu.Unlock()
	out := slices.Clone(s.requests)
	for i, r := range out {
		out[i] = MockRequest{Input: cloneMockMessages(r.Input), Options: cloneMockOptions(r.Options), ResponseFormat: cloneResponseFormat(r.ResponseFormat)}
	}
	return out
}
func cloneMockMessages(in []*schema.Message) []*schema.Message {
	out := slices.Clone(in)
	for i, v := range out {
		if v != nil {
			c := v.Clone()
			out[i] = &c
		}
	}
	return out
}
func cloneMockTools(in []*schema.ToolInfo) []*schema.ToolInfo {
	out := slices.Clone(in)
	for i, v := range out {
		if v != nil {
			c := v.Clone()
			out[i] = &c
		}
	}
	return out
}
func cloneMockPointer[T any](v *T) *T {
	if v == nil {
		return nil
	}
	c := *v
	return &c
}
func cloneMockOptions(v *Options) *Options {
	if v == nil {
		return nil
	}
	c := *v
	c.Model = cloneMockPointer(v.Model)
	c.Temperature = cloneMockPointer(v.Temperature)
	c.TopP = cloneMockPointer(v.TopP)
	c.MaxTokens = cloneMockPointer(v.MaxTokens)
	c.ToolChoice = cloneMockPointer(v.ToolChoice)
	c.Stop = slices.Clone(v.Stop)
	c.AllowedToolNames = slices.Clone(v.AllowedToolNames)
	c.Tools = cloneMockTools(v.Tools)
	return &c
}
