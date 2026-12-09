package coding

import (
	"hino/schema"
	"testing"
)

func TestCollectEvidence(t *testing.T) {
	pass := schema.ToolResult{Name: "run_command", CallID: "pass", Content: `{"passed":true,"exit_code":0,"truncated":true}`}
	fail := schema.ToolResult{Name: "run_command", CallID: "fail", Content: `{"passed":false,"exit_code":1}`}
	write := schema.ToolResult{Name: "edit_file", CallID: "edit", Content: `{"replacements":1}`}
	denied := schema.ToolResult{Name: "write_file", IsError: true}
	uncertain := schema.ToolResult{Name: "edit_file", IsError: true, OutcomeUnknown: true}
	read := schema.ToolResult{Name: "read_file", Content: `{"passed":true,"exit_code":0}`}
	offload := schema.ToolResult{Name: "run_command", ArtifactID: "ref", Content: pass.Content}
	for _, tc := range []struct {
		name           string
		batches        [][]schema.ToolResult
		want           TestStatus
		writes, errors int
		callID         string
	}{
		{"no tests", nil, TestMissing, 0, 0, ""},
		{"read text is not evidence", [][]schema.ToolResult{{read}}, TestMissing, 0, 0, ""},
		{"failed then repair then passed", [][]schema.ToolResult{{fail}, {write}, {pass}}, TestPassed, 1, 0, "pass"},
		{"passed then changed same batch", [][]schema.ToolResult{{pass, write}}, TestStale, 1, 0, "pass"},
		{"write then test same batch", [][]schema.ToolResult{{write, pass}}, TestPassed, 1, 0, "pass"},
		{"denied write no change", [][]schema.ToolResult{{pass}, {denied}}, TestPassed, 0, 1, "pass"},
		{"uncertain write invalidates", [][]schema.ToolResult{{pass}, {uncertain}}, TestStale, 0, 1, "pass"},
		{"latest result fails", [][]schema.ToolResult{{pass}, {fail}}, TestFailed, 0, 0, "fail"},
		{"offloaded result", [][]schema.ToolResult{{pass}, {offload}}, TestUnknown, 0, 0, ""},
		{"later denied command", [][]schema.ToolResult{{pass}, {{Name: "run_command", CallID: "denied", IsError: true}}}, TestUnknown, 0, 0, "denied"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := collectEvidence(tc.batches)
			if e.TestStatus != tc.want || e.SuccessfulWrites != tc.writes || e.WriteErrors != tc.errors || e.TestCallID != tc.callID {
				t.Fatalf("got %+v", e)
			}
		})
	}
}

func TestDecodeTest(t *testing.T) {
	for _, payload := range []string{``, `null`, `{}`, `{"passed":true}`, `{"exit_code":0}`, `{"passed":true,"exit_code":1}`, `{"passed":false,"exit_code":0}`, `{"passed":false,"exit_code":-1}`, `{"passed":true,"exit_code":"0"}`, `{"passed":true,"exit_code":0} extra`} {
		if got := decodeTest(schema.ToolResult{Content: payload}); got != TestUnknown {
			t.Errorf("%q: %s", payload, got)
		}
	}
}

func TestAssessOutcome(t *testing.T) {
	for _, tc := range []struct {
		status              TestStatus
		required, succeeded bool
		want                TaskOutcome
	}{
		{TestPassed, true, true, TaskUnknown},
		{TestFailed, true, true, TaskNotAchieved},
		{TestMissing, true, true, TaskNotAchieved},
		{TestStale, true, true, TaskNotAchieved},
		{TestUnknown, true, true, TaskUnknown},
		{TestFailed, false, true, TaskUnknown},
		{TestFailed, true, false, TaskUnknown},
	} {
		if got := assessOutcome(Evidence{TestStatus: tc.status}, tc.required, tc.succeeded); got != tc.want {
			t.Errorf("%+v: %s", tc, got)
		}
	}
}
