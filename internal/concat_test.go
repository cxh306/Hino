package internal

import (
	"errors"
	"reflect"
	"testing"
	"time"
)

type customChunk struct {
	Count int
}

type failingChunk struct {
	Value int
}

type unknownChunk struct{}

type score int

type replaceChunk int

var errConcatTest = errors.New("concat failed")

func init() {
	RegisterStreamChunkConcatFunc(
		func(items []customChunk) (customChunk, error) {
			var result customChunk

			for _, item := range items {
				result.Count += item.Count
			}

			return result, nil
		},
	)

	RegisterStreamChunkConcatFunc(
		func(items []failingChunk) (failingChunk, error) {
			return failingChunk{Value: 10}, errConcatTest
		},
	)

	RegisterStreamChunkConcatFunc(
		func(items []score) (score, error) {
			var result score

			for _, item := range items {
				result += item
			}

			return result, nil
		},
	)

	RegisterStreamChunkConcatFunc(
		func(items []replaceChunk) (replaceChunk, error) {
			return 1, nil
		},
	)

	RegisterStreamChunkConcatFunc(
		func(items []replaceChunk) (replaceChunk, error) {
			return 2, nil
		},
	)
}

func TestConcatRegistryBuiltins(t *testing.T) {
	cases := []struct {
		name  string
		input any
		want  any
	}{
		{
			"string",
			[]string{"Hello", "", " World"},
			"Hello World",
		},
		{
			"int",
			[]int{1, 2, 0},
			0,
		},
		{
			"float64",
			[]float64{1.5, 2.5},
			float64(2.5),
		},
		{
			"bool",
			[]bool{true, false},
			false,
		},
		{
			"duration",
			[]time.Duration{time.Second, time.Minute},
			time.Minute,
		},
		{
			"time",
			[]time.Time{
				time.Unix(1, 0),
				time.Unix(2, 0),
			},
			time.Unix(2, 0),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			input := reflect.ValueOf(tc.input)
			typ := input.Type().Elem()

			fn := GetConcatFunc(typ)
			if fn == nil {
				t.Fatal("missing concat function")
			}

			got, err := fn(input)
			if err != nil {
				t.Fatal(err)
			}

			if !reflect.DeepEqual(
				got.Interface(), tc.want,
			) {
				t.Fatalf(
					"got %v, want %v",
					got.Interface(), tc.want,
				)
			}
		})
	}
}

func TestConcatRegistryCustomType(t *testing.T) {
	fn := GetConcatFunc(
		reflect.TypeFor[customChunk](),
	)

	if fn == nil {
		t.Fatal("missing custom function")
	}

	result, err := fn(reflect.ValueOf(
		[]customChunk{
			{Count: 2},
			{Count: 3},
		},
	))

	if err != nil {
		t.Fatal(err)
	}

	got := result.Interface().(customChunk)

	if got.Count != 5 {
		t.Fatalf("count = %d, want 5", got.Count)
	}
}

func TestConcatRegistryUnknownType(t *testing.T) {
	fn := GetConcatFunc(
		reflect.TypeFor[unknownChunk](),
	)

	if fn != nil {
		t.Fatal("expected nil function")
	}
}

func TestConcatRegistryErrorPropagation(t *testing.T) {
	fn := GetConcatFunc(
		reflect.TypeFor[failingChunk](),
	)

	if fn == nil {
		t.Fatal("missing function")
	}

	result, err := fn(reflect.ValueOf(
		[]failingChunk{
			{Value: 1},
			{Value: 2},
		},
	))

	if !errors.Is(err, errConcatTest) {
		t.Fatalf("unexpected error: %v", err)
	}

	if result.Interface().(failingChunk).Value != 10 {
		t.Fatal("original result was lost")
	}
}

func TestConcatRegistryDistinctTypes(t *testing.T) {
	intFn := GetConcatFunc(reflect.TypeFor[int]())
	scoreFn := GetConcatFunc(reflect.TypeFor[score]())

	intResult, err := intFn(
		reflect.ValueOf([]int{1, 2}),
	)
	if err != nil {
		t.Fatal(err)
	}

	scoreResult, err := scoreFn(
		reflect.ValueOf([]score{1, 2}),
	)
	if err != nil {
		t.Fatal(err)
	}

	if intResult.Interface().(int) != 2 {
		t.Fatal("incorrect int strategy")
	}

	if scoreResult.Interface().(score) != 3 {
		t.Fatal("incorrect score strategy")
	}
}

func TestConcatRegistryOverwrite(t *testing.T) {
	fn := GetConcatFunc(
		reflect.TypeFor[replaceChunk](),
	)

	result, err := fn(reflect.ValueOf(
		[]replaceChunk{10, 20},
	))

	if err != nil {
		t.Fatal(err)
	}

	if result.Interface().(replaceChunk) != 2 {
		t.Fatal("registration was not overwritten")
	}
}

func TestConcatRegistryConcurrentLookup(t *testing.T) {
	for i := 0; i < 16; i++ {
		t.Run("lookup", func(t *testing.T) {
			t.Parallel()

			for j := 0; j < 100; j++ {
				fn := GetConcatFunc(
					reflect.TypeFor[string](),
				)

				result, err := fn(
					reflect.ValueOf([]string{"A", "B"}),
				)

				if err != nil {
					t.Fatal(err)
				}

				if result.Interface().(string) != "AB" {
					t.Fatal("incorrect concat result")
				}
			}
		})
	}
}

type fallbackChunk struct {
	Value string
}

type registeredMap map[string]string

func init() {
	RegisterStreamChunkConcatFunc(
		func(items []registeredMap) (registeredMap, error) {
			return registeredMap{
				"registered": "yes",
			}, nil
		},
	)
}

func TestToSliceValue(t *testing.T) {
	got, err := toSliceValue(
		[]any{"A", "B"},
	)

	if err != nil {
		t.Fatal(err)
	}

	want := []string{"A", "B"}

	if !reflect.DeepEqual(got.Interface(), want) {
		t.Fatalf("got %#v, want %#v", got.Interface(), want)
	}
}

func TestToSliceValueInvalid(t *testing.T) {
	cases := [][]any{
		{},
		{nil, "A"},
		{"A", 1},
		{"A", nil},
	}

	for _, items := range cases {
		if _, err := toSliceValue(items); err == nil {
			t.Fatalf("expected error for %#v", items)
		}
	}
}

func TestConcatItemsBuiltins(t *testing.T) {
	text, err := ConcatItems(
		[]string{"A", "", "B"},
	)

	if err != nil || text != "AB" {
		t.Fatalf("got %q, %v", text, err)
	}

	number, err := ConcatItems(
		[]int{1, 2, 0},
	)

	if err != nil || number != 0 {
		t.Fatalf("got %d, %v", number, err)
	}

	flag, err := ConcatItems(
		[]bool{true, false},
	)

	if err != nil || flag {
		t.Fatalf("got %v, %v", flag, err)
	}
}

func TestConcatItemsRegisteredType(t *testing.T) {
	got, err := ConcatItems(
		[]customChunk{
			{Count: 2},
			{Count: 3},
		},
	)

	if err != nil || got.Count != 5 {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestConcatItemsRegisteredError(t *testing.T) {
	got, err := ConcatItems(
		[]failingChunk{
			{Value: 1},
			{Value: 2},
		},
	)

	if !errors.Is(err, errConcatTest) {
		t.Fatalf("got %v", err)
	}

	if got != (failingChunk{}) {
		t.Fatalf("expected zero result, got %+v", got)
	}
}

func TestConcatItemsFallback(t *testing.T) {
	cases := []struct {
		name  string
		items []fallbackChunk
		want  fallbackChunk
		fail  bool
	}{
		{
			name: "all zero",
			items: []fallbackChunk{
				{}, {},
			},
		},
		{
			name: "one nonzero",
			items: []fallbackChunk{
				{}, {Value: "A"}, {},
			},
			want: fallbackChunk{Value: "A"},
		},
		{
			name: "multiple nonzero",
			items: []fallbackChunk{
				{Value: "A"},
				{Value: "B"},
			},
			fail: true,
		},
		{
			name: "identical nonzero",
			items: []fallbackChunk{
				{Value: "A"},
				{Value: "A"},
			},
			fail: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ConcatItems(tc.items)

			if tc.fail {
				if err == nil {
					t.Fatal("expected error")
				}
				return
			}

			if err != nil || got != tc.want {
				t.Fatalf("got %+v, %v", got, err)
			}
		})
	}
}

func TestConcatMaps(t *testing.T) {
	got, err := ConcatItems(
		[]map[string]any{
			{
				"text":  "A",
				"count": 1,
				"onlyA": true,
			},
			{
				"text":  "B",
				"count": 2,
				"onlyB": false,
			},
		},
	)

	want := map[string]any{
		"text":  "AB",
		"count": 2,
		"onlyA": true,
		"onlyB": false,
	}

	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, %v", got, err)
	}
}

func TestConcatTypedMaps(t *testing.T) {
	got, err := ConcatItems(
		[]map[int]string{
			{1: "A"},
			{1: "B", 2: "C"},
		},
	)

	want := map[int]string{
		1: "AB",
		2: "C",
	}

	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, %v", got, err)
	}
}

func TestConcatNestedMaps(t *testing.T) {
	got, err := ConcatItems(
		[]map[string]any{
			{
				"nested": map[string]any{
					"text":  "A",
					"count": 1,
				},
			},
			{
				"nested": map[string]any{
					"text":  "B",
					"count": 2,
				},
			},
		},
	)

	want := map[string]any{
		"nested": map[string]any{
			"text":  "AB",
			"count": 2,
		},
	}

	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, %v", got, err)
	}
}

func TestConcatMapNilValues(t *testing.T) {
	got, err := ConcatItems(
		[]map[string]any{
			{"text": nil, "empty": nil},
			{"text": "A"},
			{"text": nil, "empty": nil},
			{"text": "B"},
		},
	)

	want := map[string]any{
		"text":  "AB",
		"empty": nil,
	}

	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, %v", got, err)
	}

	if _, ok := got["empty"]; !ok {
		t.Fatal("nil key was deleted")
	}
}

func TestConcatMapTypeConflict(t *testing.T) {
	_, err := ConcatItems(
		[]map[string]any{
			{"value": "A"},
			{"value": 1},
		},
	)

	if err == nil {
		t.Fatal("expected type conflict")
	}
}

func TestConcatMapRegistryPriority(t *testing.T) {
	got, err := ConcatItems(
		[]registeredMap{
			{"text": "A"},
			{"text": "B"},
		},
	)

	want := registeredMap{
		"text": "AB",
	}

	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, %v", got, err)
	}
}

func TestConcatItemsEmpty(t *testing.T) {
	_, err := ConcatItems([]string(nil))

	if err == nil {
		t.Fatal("expected empty input error")
	}
}

func TestConcatItemsSingle(t *testing.T) {
	got, err := ConcatItems(
		[]fallbackChunk{
			{Value: "A"},
		},
	)

	if err != nil || got.Value != "A" {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestConcatItemsNilInterface(t *testing.T) {
	got, err := ConcatItems(
		[]any{nil, nil},
	)

	if err != nil || got != nil {
		t.Fatalf("got %v, %v", got, err)
	}
}
