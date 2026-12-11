package schema

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestDocumentMetadata(t *testing.T) {
	d := &Document{ID: "d1", Content: "text"}
	if d.String() != "text" {
		t.Fatal(d.String())
	}
	if !reflect.DeepEqual(d.SubIndexes(), []string(nil)) {
		t.Fatal("default SubIndexes")
	}
	if d.WithSubIndexes([]string{"a", "b"}) != d || !reflect.DeepEqual(d.SubIndexes(), []string{"a", "b"}) {
		t.Fatal("set SubIndexes")
	}
	d.MetaData["_sub_indexes"] = true
	if !reflect.DeepEqual(d.SubIndexes(), []string(nil)) {
		t.Fatal("wrong type SubIndexes")
	}
	d.WithSubIndexes([]string{"a", "b"})
	if !reflect.DeepEqual(d.Score(), float64(0)) {
		t.Fatal("default Score")
	}
	if d.WithScore(float64(.75)) != d || !reflect.DeepEqual(d.Score(), float64(.75)) {
		t.Fatal("set Score")
	}
	d.MetaData["_score"] = true
	if !reflect.DeepEqual(d.Score(), float64(0)) {
		t.Fatal("wrong type Score")
	}
	d.WithScore(float64(.75))
	if !reflect.DeepEqual(d.ExtraInfo(), "") {
		t.Fatal("default ExtraInfo")
	}
	if d.WithExtraInfo("source") != d || !reflect.DeepEqual(d.ExtraInfo(), "source") {
		t.Fatal("set ExtraInfo")
	}
	d.MetaData["_extra_info"] = true
	if !reflect.DeepEqual(d.ExtraInfo(), "") {
		t.Fatal("wrong type ExtraInfo")
	}
	d.WithExtraInfo("source")
	if !reflect.DeepEqual(d.DSLInfo(), map[string]any(nil)) {
		t.Fatal("default DSLInfo")
	}
	if d.WithDSLInfo(map[string]any{"q": "go"}) != d || !reflect.DeepEqual(d.DSLInfo(), map[string]any{"q": "go"}) {
		t.Fatal("set DSLInfo")
	}
	d.MetaData["_dsl"] = true
	if !reflect.DeepEqual(d.DSLInfo(), map[string]any(nil)) {
		t.Fatal("wrong type DSLInfo")
	}
	d.WithDSLInfo(map[string]any{"q": "go"})
	if !reflect.DeepEqual(d.DenseVector(), []float64(nil)) {
		t.Fatal("default DenseVector")
	}
	if d.WithDenseVector([]float64{1, 2}) != d || !reflect.DeepEqual(d.DenseVector(), []float64{1, 2}) {
		t.Fatal("set DenseVector")
	}
	d.MetaData["_dense_vector"] = true
	if !reflect.DeepEqual(d.DenseVector(), []float64(nil)) {
		t.Fatal("wrong type DenseVector")
	}
	d.WithDenseVector([]float64{1, 2})
	if !reflect.DeepEqual(d.SparseVector(), map[int]float64(nil)) {
		t.Fatal("default SparseVector")
	}
	if d.WithSparseVector(map[int]float64{2: .5}) != d || !reflect.DeepEqual(d.SparseVector(), map[int]float64{2: .5}) {
		t.Fatal("set SparseVector")
	}
	d.MetaData["_sparse_vector"] = true
	if !reflect.DeepEqual(d.SparseVector(), map[int]float64(nil)) {
		t.Fatal("wrong type SparseVector")
	}
	d.WithSparseVector(map[int]float64{2: .5})
	d.MetaData["custom"] = "kept"
	d.WithScore(0)
	if d.MetaData["custom"] != "kept" || d.Score() != 0 {
		t.Fatal("metadata lost")
	}
	raw, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	var wire map[string]any
	if err := json.Unmarshal(raw, &wire); err != nil {
		t.Fatal(err)
	}
	if wire["id"] != "d1" || wire["content"] != "text" || wire["meta_data"] == nil {
		t.Fatal(wire)
	}
}

func TestDocumentZeroValue(t *testing.T) {
	var d Document
	if d.SubIndexes() != nil || d.Score() != 0 || d.ExtraInfo() != "" || d.DSLInfo() != nil || d.DenseVector() != nil || d.SparseVector() != nil {
		t.Fatal("unexpected metadata")
	}
}
