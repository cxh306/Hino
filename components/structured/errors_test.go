package structured

import (
	"errors"
	"strings"
	"testing"

	validator "github.com/santhosh-tekuri/jsonschema/v6"
)

func TestOutputValidationError(t *testing.T) {
	registry := NewSchemaRegistry()

	_, compiled, err := GetSchema[parserPlan](registry)
	if err != nil {
		t.Fatal(err)
	}

	_, err = ParseOutput[parserPlan](
		`{"steps":[],"priority":10}`,
		compiled,
	)

	if !errors.Is(err, ErrOutputValidation) {
		t.Fatalf("unexpected error: %v", err)
	}

	var validationErr *OutputValidationError

	if !errors.As(err, &validationErr) {
		t.Fatal("expected OutputValidationError")
	}

	if len(validationErr.Issues) != 2 {
		t.Fatalf(
			"issues=%+v, want 2 issues",
			validationErr.Issues,
		)
	}

	paths := make(map[string]bool)

	for _, issue := range validationErr.Issues {
		paths[issue.Path] = true

		if issue.Message == "" {
			t.Fatal("empty validation message")
		}
	}

	if !paths["/steps"] || !paths["/priority"] {
		t.Fatalf("unexpected paths: %v", paths)
	}

	var cause *validator.ValidationError

	if !errors.As(err, &cause) {
		t.Fatal("original validation error was lost")
	}
}

func TestBuildRepairFeedback(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want string
	}{
		{
			"invalid_json",
			ErrInvalidJSON,
			"not valid JSON",
		},
		{
			"validation",
			&OutputValidationError{
				Issues: []ValidationIssue{
					{
						Path:    "/priority",
						Message: "number does not satisfy range constraints",
					},
				},
				Cause: errors.New("validation failed"),
			},
			"/priority",
		},
		{
			"decode",
			ErrOutputDecode,
			"target type",
		},
		{
			"unknown_error",
			errors.New("network error"),
			"",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := BuildRepairFeedback(tt.err)

			if tt.want == "" {
				if got != "" {
					t.Fatalf("unexpected feedback: %q", got)
				}
				return
			}

			if !strings.Contains(got, tt.want) {
				t.Fatalf(
					"feedback=%q, want containing %q",
					got, tt.want,
				)
			}
		})
	}
}

func TestJSONPointer(t *testing.T) {
	tests := []struct {
		parts []string
		want  string
	}{
		{nil, ""},
		{[]string{"priority"}, "/priority"},
		{[]string{"steps", "0"}, "/steps/0"},
		{[]string{"a/b"}, "/a~1b"},
		{[]string{"a~b"}, "/a~0b"},
		{[]string{""}, "/"},
	}

	for _, tt := range tests {
		got := jsonPointer(tt.parts)

		if got != tt.want {
			t.Fatalf(
				"jsonPointer(%v)=%q, want %q",
				tt.parts, got, tt.want,
			)
		}
	}
}

func TestRepairFeedbackIssueLimit(t *testing.T) {
	issues := make([]ValidationIssue, 100)

	for i := range issues {
		issues[i] = ValidationIssue{
			Path:    "/value",
			Message: "invalid value",
		}
	}

	feedback := BuildRepairFeedback(
		&OutputValidationError{
			Issues: issues,
		},
	)

	got := strings.Count(feedback, "- ")

	if got != maxValidationIssues {
		t.Fatalf(
			"feedback issues=%d, want %d",
			got, maxValidationIssues,
		)
	}
}

func TestRepairFeedbackNoCauseLeak(t *testing.T) {
	err := &OutputValidationError{
		Issues: []ValidationIssue{
			{
				Path:    "/priority",
				Message: "invalid value",
			},
		},
		Cause: errors.New("sensitive_internal_data"),
	}

	feedback := BuildRepairFeedback(err)

	if strings.Contains(feedback, "sensitive_internal_data") {
		t.Fatal("internal error leaked into feedback")
	}
}
