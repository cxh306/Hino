package builtin

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"

	"hino/components/structured"
	"hino/components/tool"
	"hino/schema"
)

type QueryPortInput struct {
	Port int `json:"port" jsonschema:"required,minimum=1,maximum=65535"`
}

type ProcessInfo struct {
	PID     int    `json:"pid"`
	Command string `json:"command"`
	Address string `json:"address"`
}

type QueryPortOutput struct {
	Port      int           `json:"port"`
	Occupied  bool          `json:"occupied"`
	Processes []ProcessInfo `json:"processes"`
}

func NewQueryPortTool(
	registry *structured.SchemaRegistry,
) (tool.Tool, error) {
	return tool.NewGenericTool(
		registry,
		tool.Config{
			Name:         "query_port",
			Description:  "Query visible local TCP listening processes by port",
			ParallelSafe: true,
			Capability:   schema.CapabilityRead,
		},
		queryPort,
	)
}

func queryPort(
	ctx context.Context,
	input QueryPortInput,
) (QueryPortOutput, error) {
	var zero QueryPortOutput

	if err := ctx.Err(); err != nil {
		return zero, err
	}

	if input.Port < 1 || input.Port > 65535 {
		return zero, fmt.Errorf("invalid port")
	}

	cmd := exec.CommandContext(
		ctx,
		"lsof",
		"-nP",
		fmt.Sprintf("-iTCP:%d", input.Port),
		"-sTCP:LISTEN",
		"-Fpcfn",
	)

	stdout := &limitedBuffer{limit: 64 * 1024}
	stderr := &limitedBuffer{limit: 8 * 1024}

	cmd.Stdout = stdout
	cmd.Stderr = stderr

	runErr := cmd.Run()

	if err := ctx.Err(); err != nil {
		return zero, err
	}

	if stdout.overflow || stderr.overflow {
		return zero, fmt.Errorf("lsof output exceeds limit")
	}

	exitCode := 0

	if runErr != nil {
		var exitErr *exec.ExitError

		if !errors.As(runErr, &exitErr) {
			return zero, fmt.Errorf(
				"execute lsof: %w", runErr,
			)
		}

		exitCode = exitErr.ExitCode()
	}

	processes, err := parseLsofResult(
		stdout.buf.String(),
		stderr.buf.String(),
		exitCode,
	)
	if err != nil {
		return zero, err
	}

	return QueryPortOutput{
		Port:      input.Port,
		Occupied:  len(processes) > 0,
		Processes: processes,
	}, nil
}

func parseLsofResult(
	stdout string,
	stderr string,
	exitCode int,
) ([]ProcessInfo, error) {
	// 保守处理：有诊断错误或警告时，
	// 不将查询结果解释为端口空闲。
	if strings.TrimSpace(stderr) != "" {
		return nil, fmt.Errorf("lsof reported diagnostics")
	}

	switch exitCode {
	case 0:
		return parseLsofOutput(stdout)

	case 1:
		if strings.TrimSpace(stdout) == "" {
			return []ProcessInfo{}, nil
		}

		return nil, fmt.Errorf("lsof returned incomplete results")

	default:
		return nil, fmt.Errorf(
			"lsof exited with code %d",
			exitCode,
		)
	}
}

// parseLsofOutput 将 lsof 字段格式转换为结构化结果。
func parseLsofOutput(raw string) ([]ProcessInfo, error) {
	processes := make([]ProcessInfo, 0)

	var (
		pid     int
		command string
	)

	for _, line := range strings.Split(raw, "\n") {
		if line == "" {
			continue
		}

		field := line[0]
		value := line[1:]

		switch field {
		case 'p':
			parsed, err := strconv.Atoi(value)
			if err != nil || parsed <= 0 {
				return nil, fmt.Errorf("invalid lsof pid")
			}

			pid = parsed
			command = ""

		case 'c':
			if pid == 0 {
				return nil, fmt.Errorf("missing lsof process")
			}

			command = value

		case 'f':
			// 文件描述符，本阶段不需要保存。

		case 'n':
			if pid == 0 || command == "" || value == "" {
				return nil, fmt.Errorf(
					"invalid lsof process record",
				)
			}

			processes = append(
				processes,
				ProcessInfo{
					PID:     pid,
					Command: command,
					Address: value,
				},
			)

		default:
			return nil, fmt.Errorf(
				"unexpected lsof field %q",
				field,
			)
		}
	}

	if pid != 0 && len(processes) == 0 {
		return nil, fmt.Errorf("incomplete lsof output")
	}

	return processes, nil
}

// limitedBuffer 限制外部命令的输出内存占用。
type limitedBuffer struct {
	buf      bytes.Buffer
	limit    int
	overflow bool
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	remaining := b.limit - b.buf.Len()

	if len(p) > remaining {
		b.overflow = true

		if remaining > 0 {
			_, _ = b.buf.Write(p[:remaining])
		}

		// 消费但丢弃超限部分，避免管道阻塞。
		return len(p), nil
	}

	return b.buf.Write(p)
}
