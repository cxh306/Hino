package document

import (
	"hino/components/document/parser"
	"testing"
)

func TestParserOptions(t *testing.T) {
	o := GetLoaderCommonOptions(nil, WithParserOptions(parser.WithURI("file.txt"), parser.WithExtraMeta(map[string]any{"x": 1})))
	p := parser.GetCommonOptions(nil, o.ParserOptions...)
	if p.URI != "file.txt" || p.ExtraMeta["x"] != 1 {
		t.Fatalf("%+v", p)
	}
}
func TestSpecificOptions(t *testing.T) {
	type config struct{ N int }
	l := GetLoaderImplSpecificOptions[config](nil, WrapLoaderImplSpecificOptFn(func(c *config) { c.N = 2 }))
	tr := GetTransformerImplSpecificOptions[config](nil, WrapTransformerImplSpecificOptFn(func(c *config) { c.N = 3 }))
	if l.N != 2 || tr.N != 3 {
		t.Fatal(l, tr)
	}
}
