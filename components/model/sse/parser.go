package sse

import (
	"bufio"
	"errors"
	"io"
	"strings"
)

const (
	maxLineSize  = 1024 * 1024
	maxEventSize = 4 * 1024 * 1024
)

var ErrEventTooLarge = errors.New("sse event too large")

type Event struct {
	Data string
}

type Parser struct {
	scanner *bufio.Scanner
	err     error
}

func NewParser(reader io.Reader) *Parser {
	scanner := bufio.NewScanner(reader)

	scanner.Buffer(
		make([]byte, 4096),
		maxLineSize,
	)

	return &Parser{
		scanner: scanner,
	}
}

// Next 阻塞读取下一个完整的 SSE Event。
func (p *Parser) Next() (Event, error) {
	if p.err != nil {
		return Event{}, p.err
	}

	var builder strings.Builder
	hasData := false

	for p.scanner.Scan() {
		line := p.scanner.Text()

		// 空行表示一个 Event 结束。
		if line == "" {
			if hasData {
				return Event{
					Data: builder.String(),
				}, nil
			}

			continue
		}

		// 解析 SSE 字段。
		field, value, _ := strings.Cut(line, ":")

		// 忽略注释以及其他 SSE 字段。
		if field != "data" {
			continue
		}

		// 只移除冒号后面的一个可选空格。
		value = strings.TrimPrefix(value, " ")

		size := builder.Len() + len(value)

		if hasData {
			size++
		}

		if size > maxEventSize {
			p.err = ErrEventTooLarge
			return Event{}, p.err
		}

		// 同一事件中的多个 data 字段使用换行符连接。
		if hasData {
			builder.WriteByte('\n')
		}

		builder.WriteString(value)
		hasData = true
	}

	// 传播底层 Reader 或 Scanner 错误。
	p.err = p.scanner.Err()
	if p.err == nil {
		p.err = io.EOF
	}

	// EOF 前未被空行终止的事件不进行分发。
	return Event{}, p.err
}
