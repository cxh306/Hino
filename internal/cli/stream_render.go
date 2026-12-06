package cli

import (
	"fmt"
	"io"
	"strings"

	"hino/harness/runtime"
)

// 使用 TaskID + ModelCall 区分不同子任务的模型输出。
type taskStreamKey struct {
	taskID    string
	modelCall int
}

type streamRenderer struct {
	writer io.Writer

	buffers map[taskStreamKey]*strings.Builder
}

func newStreamRenderer(
	writer io.Writer,
) *streamRenderer {
	return &streamRenderer{
		writer: writer,
		buffers: make(
			map[taskStreamKey]*strings.Builder,
		),
	}
}

func (r *streamRenderer) Render(
	event runtime.AgentEvent,
) error {
	// ReAct、Planned 及 DAG 根任务事件，
	// 继续使用原来的渲染逻辑。
	if event.TaskID == "" {
		return renderEvent(
			r.writer,
			event,
		)
	}

	key := taskStreamKey{
		taskID:    event.TaskID,
		modelCall: event.ModelCall,
	}

	switch event.Type {
	case runtime.EventTextDelta:
		// 不直接打印子任务的 TextDelta，
		// 避免不同任务的模型输出交叉拼接。
		buffer := r.buffers[key]

		if buffer == nil {
			buffer = &strings.Builder{}
			r.buffers[key] = buffer
		}

		buffer.WriteString(event.Delta)

		return nil

	case runtime.EventModelFinished,
		runtime.EventModelFailed:

		if err := r.flushTaskOutput(key); err != nil {
			return err
		}
	}

	return r.renderTaskEvent(event)
}

func (r *streamRenderer) flushTaskOutput(
	key taskStreamKey,
) error {
	buffer, exists := r.buffers[key]

	if !exists {
		return nil
	}

	delete(r.buffers, key)

	if buffer.Len() == 0 {
		return nil
	}

	_, err := fmt.Fprintf(
		r.writer,
		"\n[Task %s] [Model %d] output:\n%s\n",
		key.taskID,
		key.modelCall,
		buffer.String(),
	)

	return err
}

func (r *streamRenderer) renderTaskEvent(
	event runtime.AgentEvent,
) error {
	var output strings.Builder

	// 复用已有事件格式。
	if err := renderEvent(
		&output,
		event,
	); err != nil {
		return err
	}

	content := strings.TrimSpace(
		output.String(),
	)

	if content == "" {
		return nil
	}

	_, err := fmt.Fprintf(
		r.writer,
		"[Task %s] %s\n",
		event.TaskID,
		content,
	)

	return err
}
