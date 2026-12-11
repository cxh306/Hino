package contextmgr

import (
	"errors"
	"fmt"
	"hino/harness/token"
	"hino/schema"
)

var (
	ErrContextOverflow = errors.New("context budget exceeded")
	ErrInvalidHistory  = errors.New("invalid message history")
)

type Manager struct {
	counter token.Counter
	budget  Budget
}

type Report struct {
	OriginalTokens  int
	FinalTokens     int
	InputLimit      int
	ReservedOutput  int
	RemovedMessages int
	RemovedTurns    int
}

type turn struct {
	messages []*schema.Message
}

func NewManager(
	counter token.Counter,
	budget Budget,
) (*Manager, error) {
	if counter == nil {
		return nil, errors.New("token counter is required")
	}

	if err := budget.Validate(); err != nil {
		return nil, err
	}

	return &Manager{
		counter: counter,
		budget:  budget,
	}, nil
}

func (m *Manager) Prepare(
	request token.BudgetInput,
) (token.BudgetInput, Report, error) {
	prepared := request.Clone()

	// 1. 计算实际生效的预算。
	effective, err := m.budget.Resolve(prepared.MaxOutputTokens)
	if err != nil {
		return token.BudgetInput{}, Report{}, err
	}

	prepared.MaxOutputTokens = effective.ReservedOutput

	// 2. 将消息历史划分为 System 和多个 Turn

	system, turns, err := splitHistory(prepared.History)
	if err != nil {
		return token.BudgetInput{}, Report{}, err
	}

	// 3. 统计原始输入 Token
	originalTokens := m.counter.CountInput(prepared)

	report := Report{
		OriginalTokens: originalTokens,
		FinalTokens:    originalTokens,
		InputLimit:     effective.InputLimit(),
		ReservedOutput: effective.ReservedOutput,
	}

	// 4. 没有超出预算，直接返回快照
	if report.FinalTokens <= report.InputLimit {
		return prepared, report, nil
	}

	// 5. 从最早的 Turn 开始删除
	// 最新Turn永远保留

	for removed := 1; removed < len(turns); removed++ {
		report.RemovedTurns++
		report.RemovedMessages += len(turns[removed-1].messages)

		prepared.History = buildHistory(system, turns[removed:])
		report.FinalTokens = m.counter.CountInput(prepared)

		if report.FinalTokens <= report.InputLimit {
			return prepared, report, nil
		}
	}

	// 6. 必须保留的内容仍然超出预算
	return token.BudgetInput{}, report, fmt.Errorf(
		"%w: required=%d, limit=%d",
		ErrContextOverflow, report.FinalTokens, report.InputLimit,
	)
}

func splitHistory(
	history []*schema.Message,
) ([]*schema.Message, []turn, error) {
	var system []*schema.Message
	var turns []turn

	for i, message := range history {
		if message == nil {
			return nil, nil, fmt.Errorf("%w: nil message at %d", ErrInvalidHistory, i)
		}
		switch message.Role {
		case schema.System:
			if len(turns) > 0 {
				return nil, nil, fmt.Errorf(
					"%w: system message at index %d",
					ErrInvalidHistory,
					i,
				)
			}
			system = append(system, message)
		case schema.User:
			// 每条User Message 开启一个新的 Turn。
			turns = append(turns, turn{messages: []*schema.Message{message}})

		case schema.Assistant, schema.Tool:
			if len(turns) == 0 {
				return nil, nil, fmt.Errorf(
					"%w: message at index %d has no user turn",
					ErrInvalidHistory,
					i,
				)
			}

			current := &turns[len(turns)-1]

			current.messages = append(
				current.messages,
				message,
			)
		default:
			return nil, nil, fmt.Errorf(
				"%w: unknown role %q at index %d",
				ErrInvalidHistory,
				message.Role,
				i,
			)
		}
	}
	if len(turns) == 0 {
		return nil, nil, fmt.Errorf(
			"%w: no user turn",
			ErrInvalidHistory,
		)
	}

	return system, turns, nil
}

func buildHistory(
	system []*schema.Message,
	turns []turn,
) []*schema.Message {
	size := len(system)

	for _, t := range turns {
		size += len(t.messages)
	}

	history := make([]*schema.Message, 0, size)

	history = append(history, system...)

	for _, t := range turns {
		history = append(history, t.messages...)
	}

	return history
}
