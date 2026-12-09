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
		{name: "lookup", goal: "Find RequestLimit in the project using search_code and read_file. Return only its integer value, no explanation. Do not modify any files.", initial: map[string]string{"settings.go": lookupSource}, expected: map[string]string{"settings.go": lookupSource}, answer: "73", readPath: "settings.go", readOnly: true},
		{name: "create", goal: "Create flags.go with package demo, a blank line, and const Enabled = true, ending with a newline. Do not change any other files.", initial: map[string]string{"go.mod": module}, expected: map[string]string{"go.mod": module, "flags.go": newSource}},
		{name: "repair", goal: "Run Go tests, repair the bug in Add by changing only its arithmetic operator, do not modify tests or other files, and run Go tests again.", initial: map[string]string{"go.mod": module, "calculator.go": brokenSource, "calculator_test.go": tests}, expected: map[string]string{"go.mod": module, "calculator.go": fixedSource, "calculator_test.go": tests}, requireTest: true},
	}
}
