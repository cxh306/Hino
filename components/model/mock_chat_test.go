package model

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
	"testing"

	"hino/schema"
)

func chatStep(s string) MockStep {
	return MockStep{Chunks: []*schema.Message{{Role: schema.Assistant, Content: s}}}
}
func TestMockChatSequenceAndBinding(t *testing.T) {
	ctx := context.Background()
	base := NewMockModel(chatStep("a"), chatStep("b"), MockStep{Err: io.ErrUnexpectedEOF}, MockStep{}, chatStep("c"))
	tool := &schema.ToolInfo{Name: "search"}
	derived, err := base.WithTools([]*schema.ToolInfo{tool})
	if err != nil {
		t.Fatal(err)
	}
	tool.Name = "mutated"
	in := []*schema.Message{{Role: schema.User, Content: "question"}}
	got, err := derived.Generate(ctx, in, WithTemperature(0))
	if err != nil || got.Content != "a" {
		t.Fatalf("%+v %v", got, err)
	}
	in[0].Content = "changed"
	sr, err := derived.Stream(ctx, nil, WithTools(nil))
	if err != nil {
		t.Fatal(err)
	}
	got, err = schema.ConcatMessageStream(sr)
	if err != nil || got.Content != "b" {
		t.Fatalf("%+v %v", got, err)
	}
	for _, want := range []error{io.ErrUnexpectedEOF, ErrInvalidMockStep} {
		if _, err = base.Generate(ctx, nil); !errors.Is(err, want) {
			t.Fatalf("want %v got %v", want, err)
		}
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err = base.Generate(cancelled, nil); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	got, err = base.Generate(ctx, nil)
	if err != nil || got.Content != "c" {
		t.Fatalf("%+v %v", got, err)
	}
	if _, err = base.Generate(ctx, nil); !errors.Is(err, ErrMockExhausted) {
		t.Fatal(err)
	}
	rs := base.Requests()
	if len(rs) != 6 || rs[0].Input[0].Content != "question" || rs[0].Options.Tools[0].Name != "search" || rs[0].Options.Temperature == nil || *rs[0].Options.Temperature != 0 || rs[1].Options.Tools == nil || len(rs[1].Options.Tools) != 0 || len(rs[4].Options.Tools) != 0 {
		t.Fatalf("bad requests: %+v", rs)
	}
	rs[0].Options.Tools[0].Name = "changed"
	if base.Requests()[0].Options.Tools[0].Name != "search" {
		t.Fatal("snapshot leaked")
	}
}
func TestMockChatConcurrent(t *testing.T) {
	const n = 32
	steps := make([]MockStep, n)
	for i := range steps {
		steps[i] = chatStep(fmt.Sprint(i))
	}
	m := NewMockModel(steps...)
	out := make(chan string, n)
	var wg sync.WaitGroup
	for i := range steps {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			name := fmt.Sprint(i)
			d, err := m.WithTools([]*schema.ToolInfo{{Name: name}})
			if err != nil {
				t.Error(err)
				return
			}
			msg, err := d.Generate(context.Background(), []*schema.Message{{Content: name}})
			if err != nil {
				t.Error(err)
				return
			}
			out <- msg.Content
		}(i)
	}
	wg.Wait()
	close(out)
	seen := map[string]bool{}
	for s := range out {
		if seen[s] {
			t.Fatal("duplicate step")
		}
		seen[s] = true
	}
	if len(seen) != n || m.CallCount() != n {
		t.Fatal("missing calls")
	}
	for _, r := range m.Requests() {
		if r.Input[0].Content != r.Options.Tools[0].Name {
			t.Fatal("tool leakage")
		}
	}
}
