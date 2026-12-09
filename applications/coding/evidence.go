package coding

import (
	"encoding/json"

	"hino/schema"
)

// TestStatus is the latest observed go test evidence, not a claim of task success.
type TestStatus string

const (
	TestMissing TestStatus = "missing"
	TestPassed  TestStatus = "passed"
	TestFailed  TestStatus = "failed"
	TestStale   TestStatus = "stale"
	TestUnknown TestStatus = "unknown"
)

type TaskOutcome string

const (
	TaskUnknown     TaskOutcome = "unknown"
	TaskNotAchieved TaskOutcome = "not_achieved"
)

// Evidence is derived only from recorded tool results; it never parses the
// model's final answer. Counts are operations, not distinct files.
type Evidence struct {
	SuccessfulWrites int
	WriteErrors      int
	TestStatus       TestStatus
	TestCallID       string
}

// collectEvidence requires chronological batches from a single ReAct Run.
// Mutating tools and run_command are serialized by the existing Executor.
func collectEvidence(batches [][]schema.ToolResult) Evidence {
	e := Evidence{TestStatus: TestMissing}
	for _, batch := range batches {
		for _, r := range batch {
			switch r.Name {
			case "edit_file", "write_file":
				if r.IsError || r.OutcomeUnknown {
					e.WriteErrors++
				} else {
					e.SuccessfulWrites++
				}
				if r.OutcomeUnknown || !r.IsError {
					if e.TestStatus != TestMissing {
						e.TestStatus = TestStale
					}
				}
			case "run_command":
				e.TestCallID = r.CallID
				e.TestStatus = decodeTest(r)
			}
		}
	}
	return e
}

func decodeTest(r schema.ToolResult) TestStatus {
	if r.IsError || r.OutcomeUnknown || r.ArtifactID != "" {
		return TestUnknown
	}
	// Pointers distinguish missing fields from the valid zero/false values.
	var payload struct {
		Passed   *bool `json:"passed"`
		ExitCode *int  `json:"exit_code"`
	}
	if json.Unmarshal([]byte(r.Content), &payload) != nil || payload.Passed == nil || payload.ExitCode == nil || *payload.ExitCode < 0 || *payload.Passed != (*payload.ExitCode == 0) {
		return TestUnknown
	}
	if *payload.Passed {
		return TestPassed
	}
	return TestFailed
}

// A passed test is necessary when required, but never sufficient to certify
// arbitrary natural-language goals. A confirmed failure/missing/stale test
// means the explicit verification requirement was not achieved.
func assessOutcome(e Evidence, required, runSucceeded bool) TaskOutcome {
	if runSucceeded && required {
		switch e.TestStatus {
		case TestFailed, TestMissing, TestStale:
			return TaskNotAchieved
		}
	}
	return TaskUnknown
}
