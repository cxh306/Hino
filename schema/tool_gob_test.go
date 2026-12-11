package schema

import (
	"bytes"
	"encoding/gob"
	"github.com/eino-contrib/jsonschema"
	"testing"
)

func TestToolInfoGobRoundTrip(t *testing.T) {
	for _, in := range []ToolInfo{{Name: "none"}, {Name: "empty", ParamsOneOf: NewParamsOneOfByParams(map[string]*ParameterInfo{})}, {Name: "params", ParamsOneOf: NewParamsOneOfByParams(map[string]*ParameterInfo{"q": {Type: String, Required: true}})}, {Name: "schema", ParamsOneOf: NewParamsOneOfByJSONSchema(&jsonschema.Schema{Type: "object"})}} {
		var b bytes.Buffer
		if err := gob.NewEncoder(&b).Encode(in); err != nil {
			t.Fatal(err)
		}
		var out ToolInfo
		if err := gob.NewDecoder(&b).Decode(&out); err != nil {
			t.Fatal(err)
		}
		if out.Name != in.Name || (out.ParamsOneOf == nil) != (in.ParamsOneOf == nil) {
			t.Fatalf("%+v", out)
		}
		a, err := in.MarshalJSON()
		if err != nil {
			t.Fatal(err)
		}
		c, err := out.MarshalJSON()
		if err != nil || !bytes.Equal(a, c) {
			t.Fatalf("%s %s %v", a, c, err)
		}
	}
}
