package graph

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestNodeContextID(t *testing.T) {
	parent := context.Background()

	if _, exists := NodeIDFromContext(parent); exists {
		t.Fatal("parent should not contain node ID")
	}

	ctx, cancel := withNodeContext(parent, "A")
	defer cancel()

	id, exists := NodeIDFromContext(ctx)

	if !exists || id != "A" {
		t.Fatalf("unexpected node ID: %q", id)
	}
}

func TestNodeContextParentValue(t *testing.T) {
	type requestKey struct{}

	parent := context.WithValue(
		context.Background(),
		requestKey{},
		"request-001",
	)

	ctx, cancel := withNodeContext(
		parent,
		"A",
	)
	defer cancel()

	if ctx.Value(requestKey{}) != "request-001" {
		t.Fatal("parent context value was lost")
	}
}

func TestNodeContextDeadline(t *testing.T) {
	parent, cancelParent := context.WithTimeout(
		context.Background(),
		time.Minute,
	)
	defer cancelParent()

	ctx, cancel := withNodeContext(
		parent,
		"A",
	)
	defer cancel()

	expected, _ := parent.Deadline()

	actual, exists := ctx.Deadline()

	if !exists || !actual.Equal(expected) {
		t.Fatal("node context did not inherit deadline")
	}
}

func TestNodeContextCancel(t *testing.T) {
	parent := context.Background()

	ctxA, cancelA := withNodeContext(parent, "A")
	defer cancelA()

	ctxB, cancelB := withNodeContext(parent, "B")
	defer cancelB()

	cancelA()

	if !errors.Is(ctxA.Err(), context.Canceled) {
		t.Fatal("node A should be canceled")
	}

	if ctxB.Err() != nil {
		t.Fatal("node B should not be canceled")
	}

	if parent.Err() != nil {
		t.Fatal("parent should not be canceled")
	}
}

func TestNodeContextParentCancel(t *testing.T) {
	parent, cancelParent := context.WithCancel(
		context.Background(),
	)
	defer cancelParent()

	ctxA, cancelA := withNodeContext(parent, "A")
	defer cancelA()

	ctxB, cancelB := withNodeContext(parent, "B")
	defer cancelB()

	cancelParent()

	if !errors.Is(ctxA.Err(), context.Canceled) {
		t.Fatal("node A should be canceled")
	}

	if !errors.Is(ctxB.Err(), context.Canceled) {
		t.Fatal("node B should be canceled")
	}
}

func TestNodeContextIsolation(t *testing.T) {
	parent := context.Background()

	ctxA, cancelA := withNodeContext(parent, "A")
	defer cancelA()

	ctxB, cancelB := withNodeContext(parent, "B")
	defer cancelB()

	idA, okA := NodeIDFromContext(ctxA)
	idB, okB := NodeIDFromContext(ctxB)

	if !okA || idA != "A" {
		t.Fatal("invalid node A context")
	}

	if !okB || idB != "B" {
		t.Fatal("invalid node B context")
	}

	if ctxA == ctxB {
		t.Fatal("nodes should have independent contexts")
	}

	if _, exists := NodeIDFromContext(parent); exists {
		t.Fatal("parent context was polluted")
	}
}
