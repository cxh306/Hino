package cli

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
	"time"

	"hino/components/tool"
	"hino/harness/runtime"
)

// runChat owns one in-memory ReAct session. Each line starts a fresh Run.
func runChat(ctx context.Context, args []string, input io.Reader, stdout, stderr io.Writer, approve tool.ApprovalFunc) error {
	config, err := parseConfigFor(args, stderr, true)
	if errors.Is(err, flag.ErrHelp) {
		return nil
	}
	if err != nil {
		return err
	}
	initCtx, cancelInit := context.WithTimeout(ctx, config.Timeout)
	agent, err := buildAgent(initCtx, config, approve)
	cancelInit()
	if err != nil {
		return err
	}

	session := runtime.NewSession()
	scanner := bufio.NewScanner(input)
	// One line per prompt; use Scanner's bounded default input size.
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		if _, err := fmt.Fprint(stderr, "\nYou> "); err != nil {
			return err
		}
		if !scanner.Scan() {
			if err := ctx.Err(); err != nil {
				return err
			}
			return scanner.Err()
		}
		prompt := strings.TrimSpace(scanner.Text())
		if prompt == "" {
			continue
		}
		if prompt == "/exit" {
			return nil
		}
		turnCtx, cancel := context.WithTimeout(ctx, config.Timeout)
		runID := fmt.Sprintf("run_%d", time.Now().UnixNano())
		var result runtime.RunResult
		var runErr error
		if config.Stream {
			events, results := agent.RunInSessionStream(turnCtx, session, runID, prompt)
			result, runErr = consumeStream(events, results, stderr, cancel)
		} else {
			result, runErr = agent.RunInSession(turnCtx, session, runID, prompt)
		}
		cancel()
		if err := ctx.Err(); err != nil {
			return err
		}
		if runErr != nil {
			if err := renderStatsIfPresent(stderr, result); err != nil {
				return errors.Join(runErr, err)
			}
			if _, err := fmt.Fprintf(stderr, "Run error: %v\n", runErr); err != nil {
				return errors.Join(runErr, err)
			}
			continue
		}
		if err := renderResult(stdout, stderr, result, nil); err != nil {
			return err
		}
	}
}

func renderStatsIfPresent(writer io.Writer, result runtime.RunResult) error {
	if result.Status == "" {
		return nil
	}
	return renderStats(writer, result)
}
