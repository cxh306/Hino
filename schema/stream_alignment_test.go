package schema

import (
	"runtime"
	"testing"
)

func TestAutomaticCloseExplicit(t *testing.T) {
	r, w := Pipe[int](0)
	defer w.Close()
	r.SetAutomaticClose()
	r.SetAutomaticClose()
	r.Close()
	r.Close()
	select {
	case <-w.Done():
	default:
		t.Fatal("writer not notified")
	}
}
func TestAutomaticCloseMerge(t *testing.T) {
	a, aw := Pipe[int](1)
	b, bw := Pipe[int](1)
	defer aw.Close()
	defer bw.Close()
	a.SetAutomaticClose()
	merged := MergeStreamReaders([]*StreamReader[int]{a, b})
	a = nil
	runtime.GC()
	if aw.Send(1, nil) {
		t.Fatal("merge lost ownership")
	}
	v, err := merged.Recv()
	if err != nil || v != 1 {
		t.Fatalf("%d %v", v, err)
	}
	merged.Close()
	merged.Close()
	select {
	case <-bw.Done():
	default:
		t.Fatal("not closed")
	}
}
func TestConvertNilInterface(t *testing.T) {
	r := StreamReaderWithConvert(StreamReaderFromArray([]any{nil}), func(v any) (bool, error) { return v == nil, nil })
	defer r.Close()
	got, err := r.Recv()
	if !got || err != nil {
		t.Fatalf("%v %v", got, err)
	}
}
