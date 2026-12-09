package builtin

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestGoTestArgs(t *testing.T) {
	got, err := goTestArgs("go test ./...")
	if err != nil || !reflect.DeepEqual(got, []string{"test", "-count=1", "-timeout=90s", "./..."}) {
		t.Fatalf("%v %v", got, err)
	}
	for _, value := range []string{"", "go test", "go test ./...; echo hi", "go test -exec sh ./...", "go test ../...", "go test ./...\n", "/usr/bin/go test ./..."} {
		if _, err := goTestArgs(value); !errors.Is(err, ErrUnsupportedCommand) {
			t.Fatalf("accepted %q: %v", value, err)
		}
	}
}

func TestCommandCapture(t *testing.T) {
	capture := &commandCapture{}
	for _, p := range [][]byte{[]byte(strings.Repeat("a", commandOutputLimit)), []byte("extra")} {
		n, err := capture.Write(p)
		if n != len(p) || err != nil {
			t.Fatalf("%d %v", n, err)
		}
	}
	if len(capture.data) != commandOutputLimit || !capture.truncated {
		t.Fatalf("%d %v", len(capture.data), capture.truncated)
	}
}

func TestGoTestEnv(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "secret")
	t.Setenv("GOFLAGS", "-exec unexpected")
	t.Setenv("GOTOOLCHAIN", "auto")
	env := strings.Join(goTestEnv(), "\n")
	if strings.Contains(env, "secret") || strings.Contains(env, "unexpected") || !strings.Contains(env, "GOTOOLCHAIN=local") || !strings.Contains(env, "GOPROXY=off") {
		t.Fatal(env)
	}
}

func TestRunCommandProcessExitAndOutput(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("sh unavailable")
	}
	dir := t.TempDir()
	for _, tc := range []struct {
		name, script string
		code         int
		output       string
	}{
		{"success", `printf 'hello'; printf ' stderr' >&2`, 0, "hello stderr"},
		{"test failure", `printf 'FAIL'; exit 1`, 1, "FAIL"},
		{"cwd", `printf 'hello' > marker; printf 'cwd'`, 0, "cwd"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, err := runCommandProcess(context.Background(), dir, sh, []string{"-c", tc.script}, goTestEnv())
			if err != nil || out.ExitCode != tc.code || out.Passed != (tc.code == 0) || out.Output != tc.output || out.Truncated {
				t.Fatalf("%+v %v", out, err)
			}
		})
	}
	if _, err := os.Stat(filepath.Join(dir, "marker")); err != nil {
		t.Fatal(err)
	}
	out, err := runCommandProcess(context.Background(), dir, sh, []string{"-c", `i=0; while [ "$i" -lt 10000 ]; do printf '\377'; i=$((i+1)); done`}, goTestEnv())
	if err != nil || !out.Truncated || !utf8.ValidString(out.Output) || len(out.Output) > commandOutputLimit {
		t.Fatalf("len=%d truncated=%v err=%v", len(out.Output), out.Truncated, err)
	}
}

func TestRunCommandProcessCancellation(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("sh unavailable")
	}
	dir := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err = runCommandProcess(ctx, dir, sh, []string{"-c", `printf started > started; (sleep 1; printf escaped > escaped) & wait`}, goTestEnv())
	if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > 2*time.Second {
		t.Fatalf("%v elapsed=%v", err, time.Since(start))
	}
	if _, err := os.Stat(filepath.Join(dir, "started")); err != nil {
		t.Fatal("fixture did not start:", err)
	}
	time.Sleep(1100 * time.Millisecond)
	if _, err := os.Stat(filepath.Join(dir, "escaped")); !os.IsNotExist(err) {
		t.Fatalf("descendant survived cancellation: %v", err)
	}
}

func TestRunCommandProcessStartFailure(t *testing.T) {
	dir := t.TempDir()
	if _, err := runCommandProcess(context.Background(), dir, filepath.Join(dir, "absent"), nil, goTestEnv()); !errors.Is(err, ErrCommandNotStarted) {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := runCommandProcess(ctx, dir, filepath.Join(dir, "absent"), nil, goTestEnv()); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

// Exercise the actual Go toolchain, not a mock command. No dependencies or network.
func TestRunCommandRealGoTest(t *testing.T) {
	goPath, err := exec.LookPath("go")
	if err != nil {
		t.Skip("Go unavailable")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module demo\n\ngo 1.20\n"), 0600); err != nil {
		t.Fatal(err)
	}
	args, _ := goTestArgs("go test ./...")
	for _, tc := range []struct {
		name, body string
		passed     bool
	}{
		{"failure", `t.Fatal("expected failure")`, false}, {"success", `if 1+1 != 2 { t.Fatal("bad sum") }`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := "package demo\nimport \"testing\"\nfunc TestDemo(t *testing.T) { " + tc.body + " }\n"
			if err := os.WriteFile(filepath.Join(dir, "demo_test.go"), []byte(source), 0600); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), commandRunTimeout)
			defer cancel()
			result, err := runCommandProcess(ctx, dir, goPath, args, goTestEnv())
			if err != nil || result.Passed != tc.passed || (result.ExitCode == 0) != tc.passed || !strings.Contains(result.Output, "demo") {
				t.Fatalf("%+v %v", result, err)
			}
			if !tc.passed && !strings.Contains(result.Output, "expected failure") {
				t.Fatal(result.Output)
			}
		})
	}
}
