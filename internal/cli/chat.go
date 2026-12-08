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

// runChat owns one ReAct session, optionally backed by a local file. Each line starts a fresh Run.
func runChat(ctx context.Context, args []string, input io.Reader, stdout, stderr io.Writer, approve tool.ApprovalFunc) (returnErr error) {
	config, err := parseConfigFor(args, stderr, true)
	if errors.Is(err, flag.ErrHelp) {
		return nil
	}
	if err != nil {
		return err
	}
	session := runtime.NewSession()
	var sessionFile *runtime.SessionFile
	if config.SessionFile != "" {
		sessionFile, err = runtime.OpenSessionFile(config.SessionFile)
		if err != nil {
			return err
		}
		defer func() { returnErr = errors.Join(returnErr, sessionFile.Close()) }()
		session, err = sessionFile.Load()
		if err != nil {
			return fmt.Errorf("load session: %w", err)
		}
	}
	initCtx, cancelInit := context.WithTimeout(ctx, config.Timeout)
	agent, err := buildAgent(initCtx, config, approve)
	cancelInit()
	if err != nil {
		return err
	}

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
		// Session has already committed successful dialogue. Persist before rendering
		// or checking outer cancellation so completed turns are not silently lost.
		if sessionFile != nil && result.Status == runtime.RunSucceeded {
			if err := sessionFile.Save(session); err != nil {
				return fmt.Errorf("run finished but session save failed; previous saved dialogue retained: %w", err)
			}
		}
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
