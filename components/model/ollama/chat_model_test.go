package ollama

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"hino/components/model"
	"hino/schema"
)

func TestOllamaChatAdapter(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var p map[string]json.RawMessage
		_ = json.NewDecoder(r.Body).Decode(&p)
		if string(p["max_tokens"]) != "32" || p["max_completion_tokens"] != nil {
			t.Errorf("wrong token limit: %v", p)
		}
		fmt.Fprint(w, `{"choices":[{"index":0,"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}]}`)
	}))
	defer s.Close()
	m, err := NewOllamaModel(Config{BaseURL: s.URL, Model: "local"})
	if err != nil {
		t.Fatal(err)
	}
	got, err := m.Generate(context.Background(), []*schema.Message{{Role: schema.User, Content: "hello"}}, model.WithMaxTokens(32))
	if err != nil || got.Content != "ok" {
		t.Fatalf("%+v %v", got, err)
	}
}
