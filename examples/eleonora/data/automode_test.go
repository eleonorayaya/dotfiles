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
	for _, want := range []string{"In eleonorayaya/utena, the facilitator session (working directory ~/utena/workspaces/orchestration) may merge a reviewed non-draft pull request into dev. No agent merges a pull request. Only the user merges into main."} {
		if !slices.Contains(rules.Allow, want) {
			t.Errorf("allow rules missing %q", want)
		}
	}
	if strings.Contains(allow+strings.Join(rules.SoftDeny, "\n"), "into next") {
		t.Error("rules still mention merging into next")
	}
	deny := strings.Join(rules.SoftDeny, "\n")
	for _, want := range []string{"--force,", "main or dev", "Pushing tags", "Deleting a remote branch"} {
		if !strings.Contains(deny, want) {
			t.Errorf("soft_deny rules missing %q", want)
		}
	}
}

func TestClaudeOptionsAllowUtenaCommands(t *testing.T) {
	if !slices.Contains(ClaudeOptions().AllowedBashCommands, "utena:*") {
		t.Error("allowed bash commands missing utena:*")
	}
}

func TestSandboxAllowsWritingSharedRepos(t *testing.T) {
	if !slices.Contains(ClaudeOptions().SandboxAllowWrite, "~/utena/repos") {
		t.Error("sandbox write paths missing ~/utena/repos")
	}
}
