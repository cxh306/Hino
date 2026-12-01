package structured

import (
	"errors"
	"reflect"
	"testing"
)

type parserPlan struct {
	Steps []string `json:"steps" jsonschema:"required,minItems=1"`

	Priority int `json:"priority" jsonschema:"required,minimum=1,maximum=5"`
}

func TestParseOutput(t *testing.T) {
	registry := NewSchemaRegistry()

	_, compiled, err := GetSchema[parserPlan](registry)
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name    string
		raw     string
		want    parserPlan
		wantErr error
	}{
		{
			name: "valid",
			raw:  `{"steps":["检查端口"],"priority":3}`,
			want: parserPlan{
				Steps:    []string{"检查端口"},
				Priority: 3,
			},
		},
		{
			name:    "invalid_json",
			raw:     `{"priority":}`,
			wantErr: ErrInvalidJSON,
		},
		{
			name:    "empty",
			raw:     "",
			wantErr: ErrInvalidJSON,
		},
		{
			name:    "trailing_text",
			raw:     `{"steps":["检查端口"],"priority":3} hello`,
			wantErr: ErrInvalidJSON,
		},
		{
			name:    "multiple_json",
			raw:     `{"steps":["检查端口"],"priority":3} {}`,
			wantErr: ErrInvalidJSON,
		},
		{
			name:    "markdown",
			raw:     "```json\n{\"priority\":3}\n```",
			wantErr: ErrInvalidJSON,
		},
		{
			name:    "priority_overflow",
			raw:     `{"steps":["检查端口"],"priority":10}`,
			wantErr: ErrOutputValidation,
		},
		{
			name:    "empty_steps",
			raw:     `{"steps":[],"priority":3}`,
			wantErr: ErrOutputValidation,
		},
		{
			name:    "missing_required",
			raw:     `{"priority":3}`,
			wantErr: ErrOutputValidation,
		},
		{
			name:    "wrong_type",
			raw:     `{"steps":["检查端口"],"priority":"3"}`,
			wantErr: ErrOutputValidation,
		},
		{
			name:    "additional_property",
			raw:     `{"steps":["检查端口"],"priority":3,"extra":true}`,
			wantErr: ErrOutputValidation,
		},
		{
			name:    "null",
			raw:     `null`,
			wantErr: ErrOutputValidation,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseOutput[parserPlan](
				tt.raw,
				compiled,
			)

			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf(
						"err=%v, want=%v",
						err, tt.wantErr,
					)
				}

				if !reflect.DeepEqual(got, parserPlan{}) {
					t.Fatal("expected zero value on error")
				}

				return
			}

			if err != nil {
				t.Fatal(err)
			}

			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf(
					"got=%+v, want=%+v",
					got, tt.want,
				)
			}
		})
	}
}

func TestParseOutputNilSchema(t *testing.T) {
	_, err := ParseOutput[parserPlan](`{}`, nil)

	if !errors.Is(err, ErrNilSchema) {
		t.Fatalf("want ErrNilSchema, got %v", err)
	}
}

func TestParseOutputDecodeError(t *testing.T) {
	compiled, err := CompileSchema(
		[]byte(`{"type":"integer"}`),
	)
	if err != nil {
		t.Fatal(err)
	}

	// 200 符合 integer Schema，但超出 int8 范围。
	got, err := ParseOutput[int8]("200", compiled)

	if !errors.Is(err, ErrOutputDecode) {
		t.Fatalf("want ErrOutputDecode, got %v", err)
	}

	if got != 0 {
		t.Fatalf("want zero value, got %d", got)
	}
}
