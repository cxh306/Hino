package model

import (
	"context"
	"reflect"
	"slices"
	"testing"

	"hino/schema"
)

type bindingModel struct {
	modelName string
	tools     []*schema.ToolInfo
}

var (
	_ LegacyToolBindingChatModel = (*bindingModel)(nil)
	_ ToolCallingChatModel       = (*bindingModel)(nil)
)

func (m *bindingModel) BindTools(
	tools []*schema.ToolInfo,
) error {
	m.tools = slices.Clone(tools)
	return nil
}

func (m *bindingModel) WithTools(
	tools []*schema.ToolInfo,
) (ToolCallingChatModel, error) {
	derived := *m

	derived.tools = slices.Clone(tools)

	return &derived, nil
}

func (m *bindingModel) resolveOptions(
	opts ...Option,
) *Options {
	name := m.modelName

	base := &Options{
		Model: &name,
		Tools: slices.Clone(m.tools),
	}

	return GetCommonOptions(base, opts...)
}

func (m *bindingModel) Generate(
	ctx context.Context,
	input []*schema.Message,
	opts ...Option,
) (*schema.Message, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	resolved := m.resolveOptions(opts...)

	// Expose resolved tool names for testing.
	names := toolNames(resolved.Tools)

	return &schema.Message{
		Role: schema.Assistant,
		Extra: map[string]any{
			"model": *resolved.Model,
			"tools": names,
		},
	}, nil
}

func (m *bindingModel) Stream(
	ctx context.Context,
	input []*schema.Message,
	opts ...Option,
) (*schema.StreamReader[*schema.Message], error) {
	msg, err := m.Generate(ctx, input, opts...)

	if err != nil {
		return nil, err
	}

	return schema.StreamReaderFromArray(
		[]*schema.Message{msg},
	), nil
}

func newBindingModel(
	tools ...*schema.ToolInfo,
) *bindingModel {
	return &bindingModel{
		modelName: "test-model",
		tools:     slices.Clone(tools),
	}
}

func toolNames(
	tools []*schema.ToolInfo,
) []string {
	names := make([]string, 0, len(tools))

	for _, tool := range tools {
		names = append(names, tool.Name)
	}

	return names
}

func testTool(name string) *schema.ToolInfo {
	return &schema.ToolInfo{
		Name: name,
		Desc: "test tool",
	}
}

func assertToolNames(
	t *testing.T,
	m BaseChatModel,
	want []string,
	opts ...Option,
) {
	t.Helper()

	msg, err := m.Generate(
		context.Background(),
		nil,
		opts...,
	)

	if err != nil {
		t.Fatal(err)
	}

	got, ok := msg.Extra["tools"].([]string)

	if !ok || !slices.Equal(got, want) {
		t.Fatalf("tools = %v, want %v", got, want)
	}
}

func TestWithToolsOption(t *testing.T) {
	tools := []*schema.ToolInfo{
		testTool("search"),
		testTool("calc"),
	}

	got := GetCommonOptions(
		nil,
		WithTools(tools),
	)

	if !reflect.DeepEqual(got.Tools, tools) {
		t.Fatalf("got %+v", got.Tools)
	}
}

func TestWithToolsOptionUnset(t *testing.T) {
	got := GetCommonOptions(nil)

	if got.Tools != nil {
		t.Fatal("unset tools should remain nil")
	}
}

func TestWithToolsOptionClear(t *testing.T) {
	cases := []struct {
		name  string
		tools []*schema.ToolInfo
	}{
		{"nil", nil},
		{"empty", []*schema.ToolInfo{}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			base := &Options{
				Tools: []*schema.ToolInfo{
					testTool("search"),
				},
			}

			got := GetCommonOptions(
				base,
				WithTools(tc.tools),
			)

			if got.Tools == nil {
				t.Fatal("expected non-nil slice")
			}

			if len(got.Tools) != 0 {
				t.Fatal("tools were not cleared")
			}
		})
	}
}

func TestWithToolsOptionLastWins(t *testing.T) {
	got := GetCommonOptions(
		nil,
		WithTools([]*schema.ToolInfo{
			testTool("search"),
		}),
		WithTools([]*schema.ToolInfo{
			testTool("calc"),
		}),
	)

	if !slices.Equal(
		toolNames(got.Tools),
		[]string{"calc"},
	) {
		t.Fatal("last WithTools did not win")
	}
}

func TestWithToolChoiceOption(t *testing.T) {
	choices := []schema.ToolChoice{
		schema.ToolChoiceForbidden,
		schema.ToolChoiceAllowed,
		schema.ToolChoiceForced,
	}

	for _, choice := range choices {
		t.Run(string(choice), func(t *testing.T) {
			got := GetCommonOptions(
				nil,
				WithToolChoice(
					choice,
					"search",
					"calc",
				),
			)

			if got.ToolChoice == nil ||
				*got.ToolChoice != choice {
				t.Fatal("incorrect tool choice")
			}

			if !slices.Equal(
				got.AllowedToolNames,
				[]string{"search", "calc"},
			) {
				t.Fatal("incorrect allowed tools")
			}
		})
	}
}

func TestWithToolChoiceOptionLastWins(t *testing.T) {
	got := GetCommonOptions(
		nil,
		WithToolChoice(
			schema.ToolChoiceForced,
			"search",
		),
		WithToolChoice(
			schema.ToolChoiceAllowed,
		),
	)

	if got.ToolChoice == nil ||
		*got.ToolChoice != schema.ToolChoiceAllowed {
		t.Fatal("incorrect tool choice")
	}

	if got.AllowedToolNames != nil {
		t.Fatal("previous tool restriction was retained")
	}
}

func TestWithToolChoiceOptionUnset(t *testing.T) {
	got := GetCommonOptions(nil)

	if got.ToolChoice != nil ||
		got.AllowedToolNames != nil {
		t.Fatal("unexpected tool choice defaults")
	}
}

func TestToolBindingLegacyMutation(t *testing.T) {
	base := newBindingModel(testTool("search"))

	err := base.BindTools([]*schema.ToolInfo{
		testTool("calc"),
	})

	if err != nil {
		t.Fatal(err)
	}

	assertToolNames(t, base, []string{"calc"})
}

func TestToolBindingLegacyNonAtomic(t *testing.T) {
	base := newBindingModel()

	// Agent A binds its tools.
	if err := base.BindTools(
		[]*schema.ToolInfo{testTool("search")},
	); err != nil {
		t.Fatal(err)
	}

	// Agent B binds before Agent A generates.
	if err := base.BindTools(
		[]*schema.ToolInfo{testTool("calc")},
	); err != nil {
		t.Fatal(err)
	}

	// Agent A would now receive B's tool configuration.
	assertToolNames(t, base, []string{"calc"})
}

func TestToolBindingDerivedIsolation(t *testing.T) {
	base := newBindingModel(testTool("base"))

	search, err := base.WithTools(
		[]*schema.ToolInfo{testTool("search")},
	)
	if err != nil {
		t.Fatal(err)
	}

	calc, err := base.WithTools(
		[]*schema.ToolInfo{testTool("calc")},
	)
	if err != nil {
		t.Fatal(err)
	}

	if search == base ||
		calc == base ||
		search == calc {
		t.Fatal("expected independent model instances")
	}

	assertToolNames(t, base, []string{"base"})
	assertToolNames(t, search, []string{"search"})
	assertToolNames(t, calc, []string{"calc"})
}

func TestToolBindingSliceIsolation(t *testing.T) {
	base := newBindingModel()

	tools := []*schema.ToolInfo{
		testTool("search"),
	}

	derived, err := base.WithTools(tools)

	if err != nil {
		t.Fatal(err)
	}

	tools[0] = testTool("calc")

	assertToolNames(
		t, derived, []string{"search"},
	)
}

func TestToolBindingRebindDerived(t *testing.T) {
	base := newBindingModel(testTool("base"))

	first, err := base.WithTools(
		[]*schema.ToolInfo{testTool("search")},
	)
	if err != nil {
		t.Fatal(err)
	}

	second, err := first.WithTools(
		[]*schema.ToolInfo{testTool("calc")},
	)
	if err != nil {
		t.Fatal(err)
	}

	assertToolNames(t, base, []string{"base"})
	assertToolNames(t, first, []string{"search"})
	assertToolNames(t, second, []string{"calc"})
}

func TestToolBindingDerivedClear(t *testing.T) {
	base := newBindingModel(testTool("search"))

	derived, err := base.WithTools(nil)

	if err != nil {
		t.Fatal(err)
	}

	assertToolNames(t, derived, nil)
	assertToolNames(t, base, []string{"search"})
}

func TestToolBindingCallOverride(t *testing.T) {
	base := newBindingModel(testTool("search"))

	assertToolNames(
		t,
		base,
		[]string{"calc"},
		WithTools([]*schema.ToolInfo{
			testTool("calc"),
		}),
	)

	// The next call still uses instance-level tools.
	assertToolNames(t, base, []string{"search"})
}

func TestToolBindingCallClear(t *testing.T) {
	base := newBindingModel(testTool("search"))

	assertToolNames(
		t, base, nil,
		WithTools(nil),
	)

	assertToolNames(
		t, base, nil,
		WithTools([]*schema.ToolInfo{}),
	)

	assertToolNames(
		t, base, []string{"search"},
	)
}

func TestToolBindingResolveOptions(t *testing.T) {
	base := newBindingModel(testTool("search"))

	got := base.resolveOptions(
		WithModel("override-model"),
		WithTemperature(0.7),
		WithToolChoice(
			schema.ToolChoiceForced,
			"calc",
		),
		WithTools([]*schema.ToolInfo{
			testTool("calc"),
		}),
	)

	if got.Model == nil ||
		*got.Model != "override-model" {
		t.Fatal("incorrect model override")
	}

	if got.Temperature == nil ||
		*got.Temperature != float32(0.7) {
		t.Fatal("incorrect temperature")
	}

	if got.ToolChoice == nil ||
		*got.ToolChoice != schema.ToolChoiceForced {
		t.Fatal("incorrect tool choice")
	}

	if !slices.Equal(
		got.AllowedToolNames,
		[]string{"calc"},
	) {
		t.Fatal("incorrect allowed tools")
	}

	if !slices.Equal(
		toolNames(got.Tools),
		[]string{"calc"},
	) {
		t.Fatal("incorrect tool override")
	}

	defaults := base.resolveOptions()

	if defaults.Model == nil ||
		*defaults.Model != "test-model" {
		t.Fatal("model defaults were modified")
	}

	if defaults.ToolChoice != nil ||
		defaults.Temperature != nil {
		t.Fatal("call options leaked into defaults")
	}

	if !slices.Equal(
		toolNames(defaults.Tools),
		[]string{"search"},
	) {
		t.Fatal("bound tools were modified")
	}
}

func TestToolBindingResolvedOwnership(t *testing.T) {
	base := newBindingModel(testTool("search"))

	resolved := base.resolveOptions()

	*resolved.Model = "changed"
	resolved.Tools[0] = testTool("calc")

	if base.modelName != "test-model" {
		t.Fatal("model name was modified")
	}

	assertToolNames(t, base, []string{"search"})
}

func TestToolBindingConcurrentDerivation(t *testing.T) {
	base := newBindingModel(testTool("base"))

	for _, name := range []string{
		"search", "calc", "weather", "database",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			for i := 0; i < 100; i++ {
				derived, err := base.WithTools(
					[]*schema.ToolInfo{
						testTool(name),
					},
				)

				if err != nil {
					t.Fatal(err)
				}

				assertToolNames(
					t, derived, []string{name},
				)

				assertToolNames(
					t, base, []string{"base"},
				)
			}
		})
	}
}

func TestToolBindingConcurrentCallOptions(t *testing.T) {
	base := newBindingModel(testTool("base"))

	for _, name := range []string{
		"search", "calc", "weather", "database",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			opt := WithTools(
				[]*schema.ToolInfo{testTool(name)},
			)

			for i := 0; i < 100; i++ {
				assertToolNames(
					t, base, []string{name}, opt,
				)

				assertToolNames(
					t, base, []string{"base"},
				)
			}
		})
	}
}

func TestToolBindingModeEquivalence(t *testing.T) {
	base := newBindingModel(testTool("search"))

	ctx := context.Background()

	opts := []Option{
		WithTools([]*schema.ToolInfo{
			testTool("calc"),
		}),
		WithModel("override-model"),
	}

	generated, err := base.Generate(
		ctx, nil, opts...,
	)

	if err != nil {
		t.Fatal(err)
	}

	sr, err := base.Stream(
		ctx, nil, opts...,
	)

	if err != nil {
		t.Fatal(err)
	}

	streamed, err := schema.ConcatMessageStream(sr)

	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(generated, streamed) {
		t.Fatalf(
			"generate = %+v, stream = %+v",
			generated, streamed,
		)
	}

	assertToolNames(t, base, []string{"search"})
}
