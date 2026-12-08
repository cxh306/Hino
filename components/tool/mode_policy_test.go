package tool

import (
	"testing"

	"hino/schema"
)

func TestModePolicyMatrix(t *testing.T) {
	capabilities := []schema.ToolCapability{schema.CapabilityRead, schema.CapabilityWrite, schema.CapabilityExecute, "", "invalid"}
	for _, tc := range []struct {
		mode PermissionMode
		want []Decision
	}{
		{ModeReadOnly, []Decision{Allow, Deny, Deny, Deny, Deny}},
		{ModeApproval, []Decision{Allow, Ask, Ask, Ask, Ask}},
		{ModeAuto, []Decision{Allow, Allow, Allow, Ask, Ask}},
	} {
		p, err := NewModePolicy(tc.mode)
		if err != nil {
			t.Fatal(err)
		}
		for i, c := range capabilities {
			if got := p.Decide(schema.ToolInfo{Name: "any", Capability: c}); got != tc.want[i] {
				t.Errorf("%s/%q = %v, want %v", tc.mode, c, got, tc.want[i])
			}
		}
	}
	if _, err := NewModePolicy("typo"); err == nil {
		t.Fatal("accepted invalid mode")
	}
}
