package ollama

import (
	"context"
	"encoding/json"
	"hino/schema"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestReasoningEffortWire(t *testing.T) {
	for _, effort := range []string{"", "none"} {
		t.Run("effort="+effort, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var body map[string]json.RawMessage
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
					w.WriteHeader(400)
					return
				}
				raw, ok := body["reasoning_effort"]
				if effort == "" && ok || effort == "none" && string(raw) != `"none"` {
					t.Errorf("unexpected reasoning field: %s", raw)
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"choices":[{"index":0,"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}]}`))
			}))
			defer server.Close()
			m, err := NewOllamaModel(Config{BaseURL: server.URL + "/v1", Model: "test", ReasoningEffort: effort})
			if err != nil {
				t.Fatal(err)
			}
			if _, err = m.Generate(context.Background(), schema.GenerateRequest{History: []schema.Message{schema.UserMessage("test")}}); err != nil {
				t.Fatal(err)
			}
		})
	}
	if _, err := NewOllamaModel(Config{Model: "test", ReasoningEffort: "high"}); err == nil {
		t.Fatal("unsupported effort accepted")
	}
}
