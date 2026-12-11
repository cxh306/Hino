package openai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"hino/components/model"
	"hino/schema"
)

const textResponse = `{"choices":[{"index":0,"message":{"role":"assistant","content":"hello"},"finish_reason":"stop"}],"usage":{"prompt_tokens":100,"completion_tokens":50,"prompt_tokens_details":{"cached_tokens":20},"completion_tokens_details":{"reasoning_tokens":10}}}`

type testCall struct {
	History         []*schema.Message
	ToolInfo        []schema.ToolInfo
	MaxOutputTokens int
}

func request() testCall                     { return testCall{History: []*schema.Message{schema.UserMessage("hello")}} }
func (c testCall) input() []*schema.Message { return c.History }
func (c testCall) options() []model.Option {
	tools := make([]*schema.ToolInfo, len(c.ToolInfo))
	for i := range c.ToolInfo {
		tools[i] = &c.ToolInfo[i]
	}
	return []model.Option{model.WithTemperature(0), model.WithMaxTokens(c.MaxOutputTokens), model.WithTools(tools)}
}
func generateTest(ctx context.Context, m *OpenAIModel, c testCall) (*schema.Message, error) {
	return m.Generate(ctx, c.input(), c.options()...)
}
func wireTest(m string, c testCall, field TokenLimitField) (chatRequest, error) {
	return toChatRequest(c.input(), model.GetCommonOptions(nil, append(c.options(), model.WithModel(m))...), field, nil)
}

func testModel(t *testing.T, handler http.HandlerFunc) *OpenAIModel {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	m, err := NewOpenAIModel(Config{BaseURL: server.URL + "/v1/", APIKey: "test-secret", Model: "test-model", Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestNewOpenAIModel(t *testing.T) {
	m, err := NewOpenAIModel(Config{APIKey: "key", Model: "model"})
	if err != nil {
		t.Fatal(err)
	}
	if m.baseURL != "https://api.openai.com/v1" || m.client.Timeout != 60*time.Second {
		t.Fatal("incorrect defaults")
	}
	for _, cfg := range []Config{
		{Model: "m"}, {APIKey: "key"}, {APIKey: "key", Model: "m", Timeout: -1},
		{APIKey: "key", Model: "m", BaseURL: "ftp://host/v1"},
		{APIKey: "key", Model: "m", BaseURL: "https://host/v1?x=1"},
		{APIKey: "key", Model: "m", BaseURL: "https://host/v1/chat/completions"},
	} {
		if _, err := NewOpenAIModel(cfg); err == nil {
			t.Error("expected invalid config error")
		}
	}
}

func TestOpenAIModelGenerate(t *testing.T) {
	m := testModel(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer test-secret" || r.Header.Get("Content-Type") != "application/json" {
			t.Error("invalid HTTP request")
		}
		var body map[string]json.RawMessage
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		for k, v := range map[string]string{"model": `"test-model"`, "temperature": "0", "stream": "false", "max_completion_tokens": "1024"} {
			if string(body[k]) != v {
				t.Errorf("%s = %s, want %s", k, body[k], v)
			}
		}
		if _, ok := body["tools"]; ok {
			t.Error("empty tools should be omitted")
		}
		fmt.Fprint(w, textResponse)
	})
	req := request()
	req.MaxOutputTokens = 1024
	resp, err := generateTest(context.Background(), m, req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Content != "hello" || resp.ResponseMeta.FinishReason != schema.FinishStop || resp.ResponseMeta.Usage.TotalTokens != 150 || resp.ResponseMeta.Usage.PromptTokenDetails.CachedTokens != 20 || resp.ResponseMeta.Usage.CompletionTokensDetails.ReasoningTokens != 10 {
		t.Fatalf("unexpected response: %+v", resp)
	}
}

func TestOpenAIModelToolCalls(t *testing.T) {
	m := testModel(t, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"choices":[{"index":0,"message":{"role":"assistant","content":null,"tool_calls":[{"id":"c1","type":"function","function":{"name":"query_port","arguments":"{bad"}},{"id":"c2","type":"function","function":{"name":"read_log","arguments":"{}"}}]},"finish_reason":"tool_calls"}]}`)
	})
	resp, err := generateTest(context.Background(), m, request())
	if err != nil {
		t.Fatal(err)
	}
	if resp.ResponseMeta.FinishReason != schema.FinishToolCalls || len(resp.ToolCalls) != 2 || resp.ToolCalls[0].Function.Arguments != "{bad" || resp.ToolCalls[1].ID != "c2" {
		t.Fatalf("unexpected calls: %+v", resp)
	}
}

func TestOpenAIModelToolHistory(t *testing.T) {
	req := request()
	req.History = append(req.History, &schema.Message{Role: schema.RoleType("assistant"), ToolCalls: []schema.ToolCall{{ID: "c1", Function: schema.FunctionCall{Name: "query_port", Arguments: `{"port":8090}`}}}}, &schema.Message{Role: schema.RoleType("tool"), ToolCallID: "c1", Content: "INVALID_ARGUMENTS"})
	req.ToolInfo = []schema.ToolInfo{{Name: "query_port", ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{}), ParallelSafe: true}}
	m := testModel(t, func(w http.ResponseWriter, r *http.Request) {
		var body chatRequest
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		if len(body.Messages) != 3 || len(body.Tools) != 1 {
			t.Error("incorrect messages/tools")
			w.WriteHeader(400)
			return
		}
		a, b := body.Messages[1], body.Messages[2]
		if a.Content != nil || len(a.ToolCalls) != 1 || a.ToolCalls[0].ID != b.ToolCallID || b.Content == nil || *b.Content != "INVALID_ARGUMENTS" {
			t.Error("incorrect tool history")
		}
		if body.Tools[0].Type != "function" || !strings.Contains(string(body.Tools[0].Function.Parameters), `"type":"object"`) {
			t.Error("incorrect tool definition")
		}
		fmt.Fprint(w, textResponse)
	})
	if _, err := generateTest(context.Background(), m, req); err != nil {
		t.Fatal(err)
	}
	wire, err := wireTest("m", req, TokenLimitCompletion)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(wire)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "ParallelSafe") || strings.Contains(string(raw), "parallel_safe") || strings.Contains(string(raw), "is_error") {
		t.Fatal("internal fields leaked")
	}
}

func TestOpenAIModelAPIError(t *testing.T) {
	for _, status := range []int{401, 429, 500} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			m := testModel(t, func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(status)
				if status == 500 {
					fmt.Fprint(w, "not JSON")
					return
				}
				fmt.Fprint(w, `{"error":{"type":"invalid_request_error","code":"bad_key","message":"test-secret"}}`)
			})
			_, err := generateTest(context.Background(), m, request())
			var apiErr *APIError
			if !errors.As(err, &apiErr) || apiErr.StatusCode != status {
				t.Fatalf("got %v", err)
			}
			if strings.Contains(err.Error(), "test-secret") || strings.Contains(apiErr.Message, "test-secret") {
				t.Fatal("secret leaked")
			}
			if status != 500 && apiErr.Code != "bad_key" {
				t.Fatal("missing API error code")
			}
		})
	}
}

func TestOpenAIModelCanceled(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	m := testModel(t, func(w http.ResponseWriter, r *http.Request) {
		close(started)
		select {
		case <-r.Context().Done():
		case <-release:
		}
	})
	defer close(release)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { _, err := generateTest(ctx, m, request()); done <- err }()
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("request never started")
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("got %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("cancellation did not unblock request")
	}
}

func TestOpenAIModelInvalidResponse(t *testing.T) {
	for i, body := range []string{`not json`, `{"choices":[]}`, `{"choices":[{"index":0,"message":{"role":"assistant"},"finish_reason":"tool_calls"}]}`, `{"choices":[{"index":0,"message":{"role":"assistant","tool_calls":[{"id":"c","type":"function","function":{"name":"x"}},{"id":"c","type":"function","function":{"name":"y"}}]},"finish_reason":"tool_calls"}]}`, `{"choices":[{},{}]}`} {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			m := testModel(t, func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, body) })
			if _, err := generateTest(context.Background(), m, request()); err == nil {
				t.Fatal("expected protocol error")
			}
		})
	}
}

func TestOpenAIModelFinishReason(t *testing.T) {
	for _, tc := range []struct {
		reason string
		want   schema.FinishReason
	}{{"stop", schema.FinishStop}, {"tool_calls", schema.FinishToolCalls}, {"length", schema.FinishLength}, {"content_filter", schema.FinishRefusal}, {"other", schema.FinishUnknown}} {
		if got := fromFinishReason(tc.reason); got != tc.want {
			t.Errorf("%s: got %s", tc.reason, got)
		}
	}
	refusal := "cannot comply"
	resp, err := fromChatResponse(chatResponse{Choices: []chatChoice{{FinishReason: "stop", Message: chatResponseMessage{Role: "assistant", Refusal: &refusal, ToolCalls: []chatToolCall{{ID: "c"}}}}}})
	if err != nil || resp.ResponseMeta.FinishReason != schema.FinishRefusal || len(resp.ToolCalls) != 1 {
		t.Fatalf("refusal mishandled: %v %v", resp, err)
	}
}

func TestOpenAIModelUsage(t *testing.T) {
	got := fromChatUsage(chatUsage{PromptTokens: 100, CompletionTokens: 50, PromptTokensDetails: &promptTokensDetails{CachedTokens: 20, CacheWriteTokens: 5}, CompletionTokensDetails: &completionTokensDetails{ReasoningTokens: 10}})
	if got.TotalTokens != 150 || got.PromptTokenDetails.CachedTokens != 20 || got.PromptTokenDetails.CacheWriteTokens != 5 || got.CompletionTokensDetails.ReasoningTokens != 10 {
		t.Fatalf("got %+v", got)
	}
	got = fromChatUsage(chatUsage{PromptTokens: 1, CompletionTokens: 2})
	if got.TotalTokens != 3 || got.PromptTokenDetails.CachedTokens != 0 {
		t.Fatalf("got %+v", got)
	}
}

func TestOpenAIModelRequestIsolation(t *testing.T) {
	req := request()
	req.ToolInfo = []schema.ToolInfo{{Name: "x", ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{})}}
	sc, _ := req.ToolInfo[0].ToJSONSchema()
	original, _ := json.Marshal(sc)
	wire, err := wireTest("m", req, TokenLimitCompletion)
	if err != nil {
		t.Fatal(err)
	}
	wire.Tools[0].Function.Parameters[0] = '!'
	*wire.Messages[0].Content = "modified"
	sc, _ = req.ToolInfo[0].ToJSONSchema()
	after, _ := json.Marshal(sc)
	if !reflect.DeepEqual(after, original) || req.History[0].Content != "hello" {
		t.Fatal("request mutated")
	}
}

func TestOpenAIModelResponseLimit(t *testing.T) {
	m := testModel(t, func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, strings.Repeat("x", maxResponseBytes+1)) })
	if _, err := generateTest(context.Background(), m, request()); !errors.Is(err, ErrResponseTooLarge) {
		t.Fatalf("got %v", err)
	}
}

func TestOpenAIModelTokenLimitField(t *testing.T) {
	for _, tc := range []struct {
		field TokenLimitField
		limit int
		want  string
	}{
		{"", 1024, "max_completion_tokens"},
		{TokenLimitCompletion, 1024, "max_completion_tokens"},
		{TokenLimitLegacy, 1024, "max_tokens"},
		{TokenLimitCompletion, 0, "max_completion_tokens"},
		{TokenLimitLegacy, 0, "max_tokens"},
	} {
		t.Run(fmt.Sprintf("%s/%d", tc.field, tc.limit), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var body map[string]json.RawMessage
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
					w.WriteHeader(400)
					return
				}
				for _, key := range []string{"max_tokens", "max_completion_tokens"} {
					v, exists := body[key]
					if key == tc.want {
						if string(v) != fmt.Sprint(tc.limit) {
							t.Errorf("%s=%s", key, v)
						}
					} else if exists {
						t.Errorf("unexpected %s", key)
					}
				}
				fmt.Fprint(w, textResponse)
			}))
			defer server.Close()
			m, err := NewOpenAIModel(Config{BaseURL: server.URL + "/v1", APIKey: "key", Model: "m", TokenLimitField: tc.field})
			if err != nil {
				t.Fatal(err)
			}
			req := request()
			req.MaxOutputTokens = tc.limit
			if _, err = generateTest(context.Background(), m, req); err != nil {
				t.Fatal(err)
			}
		})
	}
	if _, err := NewOpenAIModel(Config{APIKey: "key", Model: "m", TokenLimitField: "invalid"}); err == nil {
		t.Fatal("expected invalid token field error")
	}
}
