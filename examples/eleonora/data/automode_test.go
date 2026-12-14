package data

import (
	"slices"
	"testing"
)

func TestClaudeOptionsCarryAutoModeRules(t *testing.T) {
	rules := ClaudeOptions().AutoMode
	for name, list := range map[string][]string{"environment": rules.Environment, "allow": rules.Allow, "soft_deny": rules.SoftDeny} {
		if len(list) == 0 {
			t.Errorf("%s rules empty", name)
		}
		if slices.Contains(list, "$defaults") {
			t.Errorf("%s should leave $defaults to the generator", name)
		}
	}
}
