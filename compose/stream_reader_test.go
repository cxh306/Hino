package compose

import (
	"fmt"
	"io"
	"reflect"
	"testing"

	"hino/schema"
)

func TestPackStreamReader(t *testing.T) {
	original := schema.StreamReaderFromArray(
		[]string{"hello"},
	)

	packed := packStreamReader(original)

	if packed.getType() !=
		reflect.TypeFor[*schema.StreamReader[string]]() {
		t.Fatal("incorrect reader type")
	}

	if packed.getChunkType() != reflect.TypeFor[string]() {
		t.Fatal("incorrect chunk type")
	}

	restored, ok := unpackStreamReader[string](packed)

	if !ok || restored != original {
		t.Fatal("original reader was not restored")
	}

	defer restored.Close()

	got, err := restored.Recv()

	if err != nil || got != "hello" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestUnpackStreamReaderAny(t *testing.T) {
	packed := packStreamReader(
		schema.StreamReaderFromArray(
			[]string{"a", "b"},
		),
	)

	restored, ok := unpackStreamReader[any](packed)

	if !ok {
		t.Fatal("cannot restore interface reader")
	}

	got, err := readTestStream(restored)

	if err != nil ||
		!reflect.DeepEqual(got, []any{"a", "b"}) {
		t.Fatalf("got %v, %v", got, err)
	}
}

type erasureText string

func (s erasureText) String() string {
	return string(s)
}

func TestUnpackStreamReaderInterface(t *testing.T) {
	packed := packStreamReader(
		schema.StreamReaderFromArray(
			[]erasureText{"hello"},
		),
	)

	sr, ok := unpackStreamReader[fmt.Stringer](packed)

	if !ok {
		t.Fatal("cannot restore interface reader")
	}

	defer sr.Close()

	got, err := sr.Recv()

	if err != nil || got.String() != "hello" {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestUnpackStreamReaderMismatch(t *testing.T) {
	packed := packStreamReader(
		schema.StreamReaderFromArray(
			[]string{"hello"},
		),
	)
	defer packed.close()

	got, ok := unpackStreamReader[int](packed)

	if ok || got != nil {
		t.Fatal("unexpected conversion")
	}
}

func TestUnpackStreamReaderLazy(t *testing.T) {
	calls := 0

	original := schema.StreamReaderWithConvert(
		schema.StreamReaderFromArray(
			[]string{"a", "b"},
		),
		func(v string) (string, error) {
			calls++
			return v, nil
		},
	)

	packed := packStreamReader(original)
	sr, ok := unpackStreamReader[any](packed)

	if !ok {
		packed.close()
		t.Fatal("cannot restore reader")
	}

	defer sr.Close()

	if calls != 0 {
		t.Fatal("reader was consumed eagerly")
	}

	got, err := sr.Recv()

	if err != nil || got != "a" || calls != 1 {
		t.Fatalf(
			"got %v, err=%v, calls=%d",
			got, err, calls,
		)
	}
}

func TestUnpackStreamReaderNilInterface(t *testing.T) {
	packed := packStreamReader(
		schema.StreamReaderFromArray(
			[]fmt.Stringer{nil},
		),
	)

	sr, ok := unpackStreamReader[any](packed)

	if !ok {
		packed.close()
		t.Fatal("cannot restore reader")
	}

	defer sr.Close()

	got, err := sr.Recv()

	if err != nil || got != nil {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestPackedStreamReaderCopy(t *testing.T) {
	packed := packStreamReader(
		schema.StreamReaderFromArray(
			[]string{"a", "b"},
		),
	)

	copies := packed.copy(2)

	if len(copies) != 2 {
		t.Fatal("incorrect copy count")
	}

	for _, copied := range copies {
		sr, ok := unpackStreamReader[string](copied)

		if !ok {
			copied.close()
			t.Fatal("incorrect copied reader type")
		}

		got, err := readTestStream(sr)

		if err != nil ||
			!reflect.DeepEqual(got, []string{"a", "b"}) {
			t.Fatalf("got %v, %v", got, err)
		}
	}
}

func TestPackedStreamReaderMerge(t *testing.T) {
	a := packStreamReader(
		schema.StreamReaderFromArray([]int{1, 2}),
	)

	b := packStreamReader(
		schema.StreamReaderFromArray([]int{3, 4}),
	)

	merged := a.merge([]streamReader{b})

	sr, ok := unpackStreamReader[int](merged)

	if !ok {
		merged.close()
		t.Fatal("incorrect merged reader type")
	}

	got, err := readTestStream(sr)

	if err != nil ||
		!reflect.DeepEqual(got, []int{1, 2, 3, 4}) {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestPackedStreamReaderNamedMerge(t *testing.T) {
	a := packStreamReader(
		schema.StreamReaderFromArray([]int{1}),
	)

	b := packStreamReader(
		schema.StreamReaderFromArray([]int{2}),
	)

	merged := a.mergeWithNames(
		[]streamReader{b},
		[]string{"a", "b"},
	)

	sr, ok := unpackStreamReader[int](merged)

	if !ok {
		merged.close()
		t.Fatal("incorrect reader type")
	}

	defer sr.Close()

	values := map[int]bool{}
	ended := map[string]bool{}

	for {
		v, err := sr.Recv()

		if err == io.EOF {
			break
		}

		if name, ok := schema.GetSourceName(err); ok {
			ended[name] = true
			continue
		}

		if err != nil {
			t.Fatal(err)
		}

		values[v] = true
	}

	if len(values) != 2 ||
		!values[1] || !values[2] ||
		len(ended) != 2 ||
		!ended["a"] || !ended["b"] {
		t.Fatalf("values=%v, ended=%v", values, ended)
	}
}

func TestPackedStreamReaderWithKey(t *testing.T) {
	packed := packStreamReader(
		schema.StreamReaderFromArray(
			[]string{"a", "b"},
		),
	)

	keyed := packed.withKey("answer")

	sr, ok := unpackStreamReader[map[string]any](keyed)

	if !ok {
		keyed.close()
		t.Fatal("incorrect keyed reader type")
	}

	got, err := readTestStream(sr)

	want := []map[string]any{
		{"answer": "a"},
		{"answer": "b"},
	}

	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestPackedStreamReaderClose(t *testing.T) {
	sr, sw := schema.Pipe[string](0)
	defer sw.Close()

	packed := packStreamReader(sr)

	converted, ok := unpackStreamReader[any](packed)

	if !ok {
		packed.close()
		t.Fatal("cannot unpack reader")
	}

	converted.Close()

	if !sw.Send("unread", nil) {
		t.Fatal("upstream reader was not closed")
	}
}
