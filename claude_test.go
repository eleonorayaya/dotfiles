package main

import (
	"slices"
	"strings"
	"testing"
)

func TestCoderClaudeOptionsKeepPermissions(t *testing.T) {
	opts := coderClaudeOptions()
	if !slices.Contains(opts.DeniedBashCommands, "aws:*") {
		t.Error("expected the laptop deny rules to carry over")
	}
	for _, c := range opts.AllowedBashCommands {
		if strings.HasPrefix(c, "brew ") {
			t.Errorf("unexpected macOS-only command %q", c)
		}
	}
}
