package openai

import (
	"hino/components/model"
	"hino/schema"
	"reflect"
	"testing"
)

func TestPartialToolCallModeEquivalence(t *testing.T) {
	total := 12
	sync, err := fromChatResponse(chatResponse{Choices: []chatChoice{{FinishReason: "length", Message: chatResponseMessage{Role: "assistant", ToolCalls: []chatToolCall{{ID: "c", Type: "function", Function: chatFunctionCall{Name: "query", Arguments: "{"}}}}}}, Usage: &chatUsage{PromptTokens: 3, CompletionTokens: 4, TotalTokens: &total}})
	if err != nil {
		t.Fatal(err)
	}
	f := &wireFixture{}
	addChunks(t, f, `{"choices":[{"index":0,"delta":{"role":"assistant","tool_calls":[{"index":0,"id":"c","type":"function","function":{"name":"query","arguments":"{"}}]},"finish_reason":"length"}]}`, `{"choices":[],"usage":{"prompt_tokens":3,"completion_tokens":4,"total_tokens":12}}`)
	stream, err := f.Build()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(sync, stream) {
		t.Fatalf("sync=%+v stream=%+v", sync, stream)
	}
	if sync.ResponseMeta.Usage.TotalTokens != 12 {
		t.Fatal("provider total discarded")
	}
}
func TestTokenLimitUnsetVsZero(t *testing.T) {
	name := "m"
	input := []*schema.Message{schema.UserMessage("hello")}
	req, err := toChatRequest(input, &model.Options{Model: &name}, TokenLimitLegacy, nil)
	if err != nil || req.MaxTokens != nil {
		t.Fatalf("%+v %v", req, err)
	}
	zero := 0
	req, err = toChatRequest(input, &model.Options{Model: &name, MaxTokens: &zero}, TokenLimitLegacy, nil)
	if err != nil || req.MaxTokens == nil || *req.MaxTokens != 0 {
		t.Fatalf("%+v %v", req, err)
	}
}
