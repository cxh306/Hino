package model

import (
	"bytes"
	"hino/schema"
)

// Hino extension shared by adapters that support structured output.
// It is deliberately not part of Eino's common Options.
type structuredOutputOptions struct{ format *schema.ResponseFormat }

func WithResponseFormat(f *schema.ResponseFormat) Option {
	snapshot := cloneResponseFormat(f)
	return WrapImplSpecificOptFn(func(o *structuredOutputOptions) { o.format = snapshot })
}
func ResolveResponseFormat(opts ...Option) *schema.ResponseFormat {
	return cloneResponseFormat(GetImplSpecificOptions[structuredOutputOptions](nil, opts...).format)
}
func cloneResponseFormat(f *schema.ResponseFormat) *schema.ResponseFormat {
	if f == nil {
		return nil
	}
	c := *f
	c.Schema = bytes.Clone(f.Schema)
	return &c
}
