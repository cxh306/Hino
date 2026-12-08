package tool

import (
	"errors"
	"sync"
	"testing"
)

func TestPermissionPolicy(t *testing.T) {
	var unrestricted *PermissionPolicy
	if !unrestricted.Allows("anything") {
		t.Fatal("legacy policy must allow")
	}
	var empty PermissionPolicy
	if empty.Allows("read_log") {
		t.Fatal("zero policy must deny")
	}
	names := []string{"read_config", "mcp_lookup_hint"}
	p, err := NewAllowlist(names)
	if err != nil {
		t.Fatal(err)
	}
	names[0] = "edit_file"
	if !p.Allows("read_config") || !p.Allows("mcp_lookup_hint") || p.Allows("edit_file") || p.Allows("READ_CONFIG") || p.Allows("read_artifact") {
		t.Fatal("policy must be exact, immutable and default-deny")
	}
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if !p.Allows("read_config") || p.Allows("edit_file") {
				t.Error("wrong decision")
			}
		}()
	}
	wg.Wait()
}

func TestParsePermissionPolicy(t *testing.T) {
	for _, tc := range []struct {
		mode, csv     string
		allow, denied bool
		invalid       bool
	}{
		{"", "", true, true, false},
		{"unrestricted", "", true, true, false},
		{"allowlist", "", false, false, false},
		{"allowlist", "read_log, query_port", true, false, false},
		{"allowlist", "*", false, false, true},
		{"allowlist", "read_log,", false, false, true},
		{"allowlist", "read_log,read_log", false, false, true},
		{"allowlist", " ", false, false, true},
		{"unrestricted", "read_log", false, false, true},
		{"typo", "", false, false, true},
	} {
		p, err := ParsePermissionPolicy(tc.mode, tc.csv)
		if tc.invalid {
			if !errors.Is(err, ErrInvalidConfig) {
				t.Errorf("%+v: %v", tc, err)
			}
			continue
		}
		if err != nil || p.Allows("read_log") != tc.allow || p.Allows("edit_file") != tc.denied {
			t.Errorf("%+v: %v", tc, err)
		}
	}
}
