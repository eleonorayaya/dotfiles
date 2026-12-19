package data

import (
	"github.com/eleonorayaya/shizuku/agents/claude"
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
	if strings.Contains(allow, "No agent merges") || strings.Contains(allow, "into next") {
		t.Error("allow rules carry a prohibition or a next merge")
	}
	if !strings.Contains(strings.Join(rules.Environment, "\n"), "master, next, dev,") {
		t.Error("next is not a protected branch")
	}
	if !slices.Contains(rules.SoftDeny, "Merging any pull request by any route, unless the user names that exact merge or a personal-profile rule names the exact case.") {
		t.Error("soft_deny missing the any-merge rule")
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

func TestFacilitatorMergeRuleIsPersonalOnly(t *testing.T) {
	envKeys := []string{"GIT_WORKFLOWS_MERGE_REPO", "GIT_WORKFLOWS_MERGE_CWD"}
	for name, opts := range map[string]claude.Options{
		"base":     ClaudeOptions(),
		"coder":    CoderClaudeOptions(),
		"personal": PersonalClaudeOptions(),
	} {
		allow := strings.Join(opts.AutoMode.Allow, "\n")
		has := strings.Contains(allow, "gh pr merge NUMBER -R mole-squad/utena")
		if want := name == "personal"; has != want {
			t.Errorf("%s: facilitator merge rule present = %v, want %v", name, has, want)
		}
		for _, k := range envKeys {
			_, ok := opts.Env[k]
			if want := name == "personal"; ok != want {
				t.Errorf("%s: env %s present = %v, want %v", name, k, ok, want)
			}
		}
		deny := strings.Join(opts.AutoMode.SoftDeny, "\n")
		if !strings.Contains(deny, "never ready (gh pr ready), approve, queue") {
			t.Errorf("%s: soft_deny missing the never ready/approve/queue/merge rule", name)
		}
	}
	p := PersonalClaudeOptions()
	if p.Env["GIT_WORKFLOWS_MERGE_REPO"] != "mole-squad/utena" || p.Env["GIT_WORKFLOWS_MERGE_CWD"] != "~/utena/workspaces/orchestration" {
		t.Errorf("personal env wrong: %v", p.Env)
	}
	rule := strings.Join(p.AutoMode.Allow, "\n")
	for _, want := range []string{"~/utena/workspaces/orchestration", "gh pr ready NUMBER -R mole-squad/utena", "--squash or --merge", "--match-head-commit SHA", "base is main", "merge queue", "--admin, --auto, --delete-branch, gh api merge calls", "self-approval"} {
		if !strings.Contains(rule, want) {
			t.Errorf("personal allow rules missing %q", want)
		}
	}
	if len(ClaudeOptions().AutoMode.Allow) == len(p.AutoMode.Allow) {
		t.Error("personal rules mutated or equal to shared rules")
	}
}
