package prompt

import (
	"context"
	"hino/schema"
	"testing"
)

func TestTemplateFormats(t *testing.T) {
	for _, tc := range []struct {
		kind    schema.FormatType
		pattern string
	}{{schema.FString, "hello {name}"}, {schema.GoTemplate, "hello {{.name}}"}, {schema.Jinja2, "hello {{ name }}"}} {
		tpl := FromMessages(tc.kind, schema.UserMessage(tc.pattern), schema.MessagesPlaceholder("history", true))
		msgs, err := tpl.Format(context.Background(), map[string]any{"name": "Hino"})
		if err != nil || len(msgs) != 1 || msgs[0].Content != "hello Hino" {
			t.Fatalf("%v %v", msgs, err)
		}
	}
}
func TestPlaceholderAndMissingKey(t *testing.T) {
	tpl := FromMessages(schema.GoTemplate, schema.MessagesPlaceholder("history", false))
	_, err := tpl.Format(context.Background(), nil)
	if err == nil {
		t.Fatal("missing history")
	}
	m := schema.UserMessage("original")
	msgs, err := tpl.Format(context.Background(), map[string]any{"history": []*schema.Message{m}})
	if err != nil || len(msgs) != 1 || msgs[0] != m {
		t.Fatalf("%v %v", msgs, err)
	}
	_, err = FromMessages(schema.GoTemplate, schema.UserMessage("{{.missing}}")).Format(context.Background(), nil)
	if err == nil {
		t.Fatal("missing key")
	}
}
func TestJinjaFileAccessDisabled(t *testing.T) {
	_, err := FromMessages(schema.Jinja2, schema.UserMessage(`{% include "/etc/passwd" %}`)).Format(context.Background(), nil)
	if err == nil {
		t.Fatal("file access allowed")
	}
}
