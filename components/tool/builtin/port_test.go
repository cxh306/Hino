package builtin

import (
	"reflect"
	"testing"
)

func TestParseLsofOutput(t *testing.T) {
	raw := `p68301
cserver
f10
n127.0.0.1:8090
`

	want := []ProcessInfo{
		{
			PID:     68301,
			Command: "server",
			Address: "127.0.0.1:8090",
		},
	}

	got, err := parseLsofOutput(raw)
	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got=%+v, want=%+v", got, want)
	}
}

func TestParseLsofMultipleProcesses(t *testing.T) {
	raw := `p68301
cserver
f10
n127.0.0.1:8090
f11
n[::1]:8090
p68302
cworker
f8
n*:8090
`

	want := []ProcessInfo{
		{68301, "server", "127.0.0.1:8090"},
		{68301, "server", "[::1]:8090"},
		{68302, "worker", "*:8090"},
	}

	got, err := parseLsofOutput(raw)
	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got=%+v, want=%+v", got, want)
	}
}

func TestParseLsofEmpty(t *testing.T) {
	got, err := parseLsofOutput("")
	if err != nil {
		t.Fatal(err)
	}

	if got == nil || len(got) != 0 {
		t.Fatal("expected non-nil empty slice")
	}
}

func TestParseLsofInvalid(t *testing.T) {
	tests := []string{
		"pabc\ncserver\nn*:8090",
		"p-1\ncserver\nn*:8090",
		"n*:8090",
		"p123\nn*:8090",
		"p123\ncserver",
	}

	for _, raw := range tests {
		_, err := parseLsofOutput(raw)

		if err == nil {
			t.Errorf("expected error for %q", raw)
		}
	}
}

func TestParseLsofResult(t *testing.T) {
	tests := []struct {
		name     string
		stdout   string
		stderr   string
		exitCode int
		wantErr  bool
		wantLen  int
	}{
		{
			name:    "success",
			stdout:  "p123\ncserver\nf10\nn*:8090",
			wantLen: 1,
		},
		{
			name:     "no_match",
			exitCode: 1,
		},
		{
			name:     "permission_error",
			stderr:   "permission denied",
			exitCode: 1,
			wantErr:  true,
		},
		{
			name:     "partial_result",
			stdout:   "p123\ncserver\nn*:8090",
			exitCode: 1,
			wantErr:  true,
		},
		{
			name:     "unexpected_exit",
			exitCode: 2,
			wantErr:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseLsofResult(
				tt.stdout,
				tt.stderr,
				tt.exitCode,
			)

			if (err != nil) != tt.wantErr {
				t.Fatalf("unexpected error: %v", err)
			}

			if err == nil && len(got) != tt.wantLen {
				t.Fatalf("unexpected results: %+v", got)
			}
		})
	}
}

func TestLimitedBuffer(t *testing.T) {
	buf := &limitedBuffer{limit: 4}

	n, err := buf.Write([]byte("123456"))

	if err != nil || n != 6 {
		t.Fatalf("n=%d, err=%v", n, err)
	}

	if !buf.overflow {
		t.Fatal("expected overflow")
	}

	if buf.buf.String() != "1234" {
		t.Fatalf("unexpected buffer: %q", buf.buf.String())
	}
}
