package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"hino/components/tool"
	"hino/schema"
)

const approvalTimeout = 2 * time.Minute

// A single prompt at a time, even if independent workers request approval.
// Only the controlling terminal is accepted; piped input is not authorization.
func newTerminalApprover() tool.ApprovalFunc {
	gate := make(chan struct{}, 1)
	return func(ctx context.Context, info schema.ToolInfo, call schema.ToolCall) (bool, error) {
		select {
		case gate <- struct{}{}:
		case <-ctx.Done():
			return false, ctx.Err()
		}
		defer func() { <-gate }()
		if err := ctx.Err(); err != nil {
			return false, err
		}
		ctx, cancel := context.WithTimeout(ctx, approvalTimeout)
		defer cancel()
		tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
		if err != nil {
			return false, err
		}
		defer tty.Close()
		deadline, _ := ctx.Deadline()
		// Fail closed when the terminal cannot support cancellable I/O.
		if err := tty.SetDeadline(deadline); err != nil {
			return false, err
		}
		stop := context.AfterFunc(ctx, func() { _ = tty.SetDeadline(time.Now()) })
		defer stop()
		approved, err := readApproval(ctx, tty, tty, info, call)
		if ctx.Err() != nil {
			return false, ctx.Err()
		}
		return approved, err
	}
}

func readApproval(ctx context.Context, reader io.Reader, writer io.Writer, info schema.ToolInfo, call schema.ToolCall) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	// Never approve a truncated view of arguments. Escape terminal control characters.
	if len(call.Arguments) > 4096 {
		return false, errors.New("approval arguments exceed display limit")
	}
	capability := info.Capability
	if capability != schema.CapabilityRead && capability != schema.CapabilityWrite && capability != schema.CapabilityExecute {
		capability = "unknown"
	}
	if _, err := fmt.Fprintf(writer, "\nAuthorization required for one operation\nCapability: %s\nTool: %q\nArguments: %q\nExecute this exact call? [y/N] ", capability, call.Name, call.Arguments); err != nil {
		return false, err
	}
	line, err := bufio.NewReaderSize(reader, 128).ReadSlice('\n')
	if err != nil {
		return false, err
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	return strings.EqualFold(strings.TrimSpace(string(line)), "y"), nil
}
