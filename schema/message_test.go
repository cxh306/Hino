package schema

import "testing"

func TestMessageRoles(t *testing.T) {
	cases := []struct {
		message Message
		role    RoleType
	}{
		{SystemMessage("system"), System},
		{UserMessage("question"), User},
		{AssistantMessage("answer"), Assistant},
		{ToolMessage(ToolResult{}), Tool},
	}

	for _, tc := range cases {
		if tc.message.Role != tc.role {
			t.Fatalf(
				"role = %s, want %s",
				tc.message.Role, tc.role,
			)
		}
	}
}

func TestMessageToolCallCorrelation(t *testing.T) {
	index := 0

	assistant := AssistantMessage(
		"",
		ToolCall{
			Index: &index,
			ID:    "call_1",
			Type:  "function",
			Function: FunctionCall{
				Name:      "search",
				Arguments: `{"query":"Go"}`,
			},
		},
	)

	result := ToolMessage(ToolResult{
		CallID:  "call_1",
		Name:    "search",
		Content: "result",
	})

	if len(assistant.ToolCalls) != 1 {
		t.Fatal("missing tool call")
	}

	call := assistant.ToolCalls[0]

	if call.ID != result.ToolCallID {
		t.Fatal("incorrect call correlation")
	}

	if call.Function.Name != result.ToolName {
		t.Fatal("incorrect tool name")
	}

	if call.Index == nil || *call.Index != 0 {
		t.Fatal("incorrect tool index")
	}
}

func TestMessagePartialArguments(t *testing.T) {
	message := AssistantMessage(
		"",
		ToolCall{
			Function: FunctionCall{
				Arguments: `{"query":`,
			},
		},
	)

	if message.ToolCalls[0].Function.Arguments !=
		`{"query":` {
		t.Fatal("partial arguments lost")
	}

	if message.ResponseMeta != nil {
		t.Fatal("unexpected response metadata")
	}
}

func TestMessageClone(t *testing.T) {
	index := 0

	original := Message{
		Role: Assistant,
		ToolCalls: []ToolCall{
			{
				Index: &index,
				Extra: map[string]any{
					"source": "original",
				},
			},
		},
		ResponseMeta: &ResponseMeta{
			Usage: &TokenUsage{
				InputTokens: 10,
			},
			LogProbs: &LogProbs{
				Content: []LogProb{
					{
						Bytes: []int64{65},
						TopLogProbs: []TopLogProb{
							{Bytes: []int64{66}},
						},
					},
				},
			},
		},
		Extra: map[string]any{
			"model": "original",
		},
	}

	cloned := original.Clone()

	*cloned.ToolCalls[0].Index = 1
	cloned.ToolCalls[0].Extra["source"] = "changed"
	cloned.Extra["model"] = "changed"
	cloned.ResponseMeta.Usage.InputTokens = 20
	cloned.ResponseMeta.LogProbs.Content[0].Bytes[0] = 0
	cloned.ResponseMeta.LogProbs.Content[0].
		TopLogProbs[0].Bytes[0] = 0

	if *original.ToolCalls[0].Index != 0 {
		t.Fatal("shared index")
	}

	if original.ToolCalls[0].Extra["source"] != "original" {
		t.Fatal("shared tool extra map")
	}

	if original.Extra["model"] != "original" {
		t.Fatal("shared message extra map")
	}

	if original.ResponseMeta.Usage.InputTokens != 10 {
		t.Fatal("shared usage")
	}

	if original.ResponseMeta.LogProbs.Content[0].Bytes[0] != 65 {
		t.Fatal("shared log probability bytes")
	}

	if original.ResponseMeta.LogProbs.Content[0].
		TopLogProbs[0].Bytes[0] != 66 {
		t.Fatal("shared top log probability bytes")
	}
}
