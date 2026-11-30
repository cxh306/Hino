package model

import (
	"context"
	"errors"
	"hino/schema"
	"sync"
)

var (
	ErrMockExhausted = errors.New(
		"mock responses exhausted",
	)

	ErrInvalidMockStep = errors.New(
		"invalid mock step: expected exactly one of response or error",
	)
)

type MockStep struct {
	Response *schema.GenerateResponse
	Err      error
}

type MockModel struct {
	mu sync.Mutex

	index    int
	requests []schema.GenerateRequest
	steps    []MockStep
}

// 编译期接口检查。
var _ ChatModel = (*MockModel)(nil)

func NewMockModel(steps ...MockStep) *MockModel {
	copied := make([]MockStep, len(steps))

	for i, step := range steps {
		copied[i] = step

		if step.Response != nil {
			response := step.Response.Clone()
			copied[i].Response = &response
		}
	}

	return &MockModel{
		steps: copied,
	}
}

func (m *MockModel) Generate(
	ctx context.Context,
	request schema.GenerateRequest,
) (*schema.GenerateResponse, error) {

	m.mu.Lock()
	defer m.mu.Unlock()

	// 已取消的请求不计入调用次数。
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	// 记录请求快照。
	m.requests = append(
		m.requests,
		request.Clone(),
	)

	// 检查预设响应是否耗尽。
	if m.index >= len(m.steps) {
		return nil, ErrMockExhausted
	}

	// 获取并消费当前 Step。
	step := m.steps[m.index]
	m.index++

	// 检查 MockStep 合法性。
	switch {
	case (step.Response == nil) == (step.Err == nil):
		return nil, ErrInvalidMockStep

	case step.Err != nil:
		return nil, step.Err

	default:
		response := step.Response.Clone()
		return &response, nil
	}
}

func (m *MockModel) CallCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()

	return len(m.requests)
}

func (m *MockModel) Requests() []schema.GenerateRequest {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.requests == nil {
		return nil
	}

	result := make(
		[]schema.GenerateRequest,
		len(m.requests),
	)

	for i, request := range m.requests {
		result[i] = request.Clone()
	}

	return result
}
