package main

import (
	"bytes"
	"github.com/spf13/cobra"
	"strings"
	"testing"
)

func TestHelpNeverSaysShizuku(t *testing.T) {
	root := newCommand()
	root.InitDefaultHelpCmd()
	root.InitDefaultCompletionCmd()

	var check func(cmd *cobra.Command)
	check = func(cmd *cobra.Command) {
		var out bytes.Buffer
		cmd.SetOut(&out)
		if err := cmd.Help(); err != nil {
			t.Fatalf("failed to render help of %q: %v", cmd.CommandPath(), err)
		}
		if strings.Contains(strings.ToLower(out.String()), "shizuku") {
			t.Errorf("help of %q says shizuku:\n%s", cmd.CommandPath(), out.String())
		}
		for _, sub := range cmd.Commands() {
			check(sub)
		}
	}
	check(root)
}
