package microvm

import (
	"testing"

	"github.com/hashicorp/go-cty/cty"
)

// An unset privileged must stay nil (the team's default) and an explicit
// false must be sent: omitting it would create a privileged MicroVM on a
// team with Docker workloads.
func TestExpandPrivileged(t *testing.T) {
	config := func(v cty.Value) cty.Value {
		return cty.ObjectVal(map[string]cty.Value{"privileged": v})
	}
	yes, no := true, false

	tests := []struct {
		name string
		raw  cty.Value
		want *bool
	}{
		{name: "unset", raw: config(cty.NullVal(cty.Bool))},
		{name: "unknown", raw: config(cty.UnknownVal(cty.Bool))},
		{name: "false", raw: config(cty.False), want: &no},
		{name: "true", raw: config(cty.True), want: &yes},
		{name: "no raw config", raw: cty.NilVal},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := expandPrivileged(tc.raw)
			if (got == nil) != (tc.want == nil) || (got != nil && *got != *tc.want) {
				t.Errorf("expandPrivileged() = %v, want %v", got, tc.want)
			}
		})
	}
}
