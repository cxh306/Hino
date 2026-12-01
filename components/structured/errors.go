package structured

import (
	"errors"
	"fmt"
	"strings"

	validator "github.com/santhosh-tekuri/jsonschema/v6"
)

var (
	ErrInvalidJSON      = errors.New("invalid output json")
	ErrOutputValidation = errors.New("output schema validation failed")
	ErrOutputDecode     = errors.New("output decode failed")
	ErrNilSchema        = errors.New("compiled schema cannot be nil")
	ErrRepairExhausted  = errors.New("structured output repair exhausted")
)

const maxValidationIssues = 8

type ValidationIssue struct {
	Path    string
	Message string
}

type OutputValidationError struct {
	Issues []ValidationIssue
	Cause  error
}

func (e *OutputValidationError) Error() string {
	return fmt.Sprintf(
		"%s: %d issue(s)",
		ErrOutputValidation,
		len(e.Issues),
	)
}

func (e *OutputValidationError) Unwrap() error {
	return e.Cause
}

func (e *OutputValidationError) Is(target error) bool {
	return target == ErrOutputValidation
}

// wrapValidationError 将校验库错误转换为框架内部错误。
func wrapValidationError(err error) error {
	var validationErr *validator.ValidationError

	if !errors.As(err, &validationErr) {
		return fmt.Errorf("validate output: %w", err)
	}

	issues := make([]ValidationIssue, 0)

	collectIssues(validationErr, &issues)

	return &OutputValidationError{
		Issues: issues,
		Cause:  err,
	}
}

// collectIssues 递归提取错误树中的叶子节点。
func collectIssues(
	err *validator.ValidationError,
	issues *[]ValidationIssue,
) {
	if err == nil || len(*issues) >= maxValidationIssues {
		return
	}

	if len(err.Causes) > 0 {
		for _, cause := range err.Causes {
			collectIssues(cause, issues)

			if len(*issues) >= maxValidationIssues {
				break
			}
		}

		return
	}

	*issues = append(*issues, ValidationIssue{
		Path:    jsonPointer(err.InstanceLocation),
		Message: validationMessage(err),
	})
}

// jsonPointer 将路径数组转换为 JSON Pointer。
func jsonPointer(parts []string) string {
	var builder strings.Builder

	for _, part := range parts {
		part = strings.ReplaceAll(part, "~", "~0")
		part = strings.ReplaceAll(part, "/", "~1")

		builder.WriteByte('/')
		builder.WriteString(part)
	}

	return builder.String()
}

// validationMessage 根据失败的 Schema 关键字生成反馈。
// 不直接使用原始错误文本，避免泄露实际输入值。
func validationMessage(err *validator.ValidationError) string {
	if err.ErrorKind == nil {
		return "value does not satisfy schema constraints"
	}

	path := err.ErrorKind.KeywordPath()

	if len(path) == 0 {
		return "value does not satisfy schema constraints"
	}

	switch path[0] {
	case "type":
		return "value has an incorrect type"

	case "required":
		return "required properties are missing"

	case "additionalProperties":
		return "additional properties are not allowed"

	case "minimum", "maximum",
		"exclusiveMinimum", "exclusiveMaximum":
		return "number does not satisfy range constraints"

	case "minItems", "maxItems":
		return "array does not satisfy length constraints"

	case "minLength", "maxLength":
		return "string does not satisfy length constraints"

	case "enum", "const":
		return "value is not an allowed value"

	case "pattern", "format":
		return "string does not satisfy format constraints"

	case "uniqueItems":
		return "array items must be unique"

	case "multipleOf":
		return "number does not satisfy multipleOf constraint"

	default:
		return "value does not satisfy schema constraints"
	}
}

// BuildRepairFeedback 将结构化错误转换为模型纠错提示。
func BuildRepairFeedback(err error) string {
	var validationErr *OutputValidationError

	switch {
	case errors.Is(err, ErrInvalidJSON):
		return "Your previous output is not valid JSON. " +
			"Return exactly one valid JSON value without markdown or explanations."

	case errors.As(err, &validationErr):
		var builder strings.Builder

		builder.WriteString(
			"Your previous output failed JSON Schema validation.\n",
		)

		builder.WriteString("Validation issues:\n")

		for i, issue := range validationErr.Issues {
			if i >= maxValidationIssues {
				break
			}

			path := issue.Path
			if path == "" {
				path = "(root)"
			}

			// 对路径进行转义并限制长度。
			path = fmt.Sprintf("%q", path)
			if len(path) > 160 {
				path = "(path omitted)"
			}

			message := issue.Message
			if len(message) > 160 {
				message = "value violates schema constraints"
			}

			fmt.Fprintf(
				&builder,
				"- %s: %s\n",
				path,
				message,
			)
		}

		builder.WriteString(
			"Return a corrected JSON value only. " +
				"Ensure it conforms to the original JSON Schema.",
		)

		return builder.String()

	case errors.Is(err, ErrOutputValidation):
		return "Your previous output violates the JSON Schema. " +
			"Correct the output according to the original schema."

	case errors.Is(err, ErrOutputDecode):
		return "Your previous output cannot be converted to the target type. " +
			"Correct the field types and values, and return JSON only."

	default:
		return ""
	}
}
