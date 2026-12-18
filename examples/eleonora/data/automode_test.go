package data

import (
	"slices"
	"strings"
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

func TestAutoModeRulesCoverWorkspaceCheckouts(t *testing.T) {
	rules := ClaudeOptions().AutoMode
	for name, list := range map[string][]string{"environment": rules.Environment, "allow": rules.Allow, "soft_deny": rules.SoftDeny} {
		joined := strings.Join(list, "\n")
		if strings.Contains(joined, "starting checkout") {
			t.Errorf("%s still refers to the starting checkout", name)
		}
	}
	allow := strings.Join(rules.Allow, "\n")
	for _, want := range []string{"cd CHECKOUT", "sh -c", "git -C", "--force-with-lease", "another agent-owned branch"} {
		if !strings.Contains(allow, want) {
			t.Errorf("allow rules missing %q", want)
		}
	}
	deny := strings.Join(rules.SoftDeny, "\n")
	for _, want := range []string{"--force,", "main or next", "Pushing tags", "Deleting a remote branch"} {
		if !strings.Contains(deny, want) {
			t.Errorf("soft_deny rules missing %q", want)
		}
	}
}

func TestUtenaIsAnAllowedCommandNotAnAutoModeRule(t *testing.T) {
	opts := ClaudeOptions()
	if !slices.Contains(opts.AllowedBashCommands, "utena:*") {
		t.Error("allowed bash commands missing utena:*")
	}
	if strings.Contains(strings.Join(opts.AutoMode.Allow, "\n"), "utena CLI") {
		t.Error("auto mode allow rules should not carry a utena rule")
	}
}

func TestSandboxAllowsWritingSharedRepos(t *testing.T) {
	if !slices.Contains(ClaudeOptions().SandboxAllowWrite, "~/utena/repos") {
		t.Error("sandbox write paths missing ~/utena/repos")
	}
}
