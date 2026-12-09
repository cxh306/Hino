// Package evaluation grades small synthetic coding tasks using deterministic evidence.
package evaluation

const (
	lookupSource = "package demo\n\nconst RequestLimit = 73\n"
	newSource    = "package demo\n\nconst Enabled = true\n"
	brokenSource = "package demo\n\nfunc Add(a, b int) int { return a - b }\n"
	fixedSource  = "package demo\n\nfunc Add(a, b int) int { return a + b }\n"
	module       = "module demo\n\ngo 1.23\n"
	tests        = "package demo\n\nimport \"testing\"\n\nfunc TestAdd(t *testing.T) {\n\tif got := Add(2, 3); got != 5 { t.Fatalf(\"expected 5, got %d\", got) }\n}\n"
)

type testCase struct {
	name, goal        string
	initial, expected map[string]string
	answer, readPath  string
	requireTest       bool
	readOnly          bool
}

// The grader's expected files are separate from the runner's input.
func cases() []testCase {
	return []testCase{
		{name: "lookup", goal: "Find RequestLimit. First call search_code to locate the declaration. Then call read_file on the matching source to confirm the value, even if the search preview shows it. After both calls succeed, return only the integer value. Do not modify any files.", initial: map[string]string{"settings.go": lookupSource}, expected: map[string]string{"settings.go": lookupSource}, answer: "73", readPath: "settings.go", readOnly: true},
		{name: "create", goal: "Create flags.go with package demo, a blank line, and const Enabled = true, ending with a newline. Do not change any other files.", initial: map[string]string{"go.mod": module}, expected: map[string]string{"go.mod": module, "flags.go": newSource}},
		{name: "repair", goal: "First call run_command with go test ./... to observe the failure before changing any files. After that test fails, read the implementation of Add and use edit_file to change only its arithmetic operator. Finally call run_command with go test ./... again to verify the repair. Leave the tests and all other files unchanged.", initial: map[string]string{"go.mod": module, "calculator.go": brokenSource, "calculator_test.go": tests}, expected: map[string]string{"go.mod": module, "calculator.go": fixedSource, "calculator_test.go": tests}, requireTest: true},
	}
}
