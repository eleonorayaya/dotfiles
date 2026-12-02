package main

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/eleonorayaya/shizuku/app"
	"github.com/eleonorayaya/shizuku/examples/eleonora/data"
)

const (
	allowJSON = "{\"decision\":\"allow\"}\n"
	denyJSON  = "{\"decision\":\"deny\",\"reason\":\"denied by shared policy\"}\n"
)

func quietWarnings(t *testing.T) {
	t.Helper()
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })
}

func profileAgents(t *testing.T, profile string) (map[string]app.Agent, *app.Context, app.AgentContext) {
	t.Helper()
	agents, ctx, agentCtx, err := newBuilder().ProfileAgents(profile, t.TempDir())
	if err != nil {
		t.Fatalf("ProfileAgents: %v", err)
	}
	byName := map[string]app.Agent{}
	for _, a := range agents {
		byName[a.Name()] = a
	}
	return byName, ctx, agentCtx
}

type crushOutput struct {
	files  map[string]string
	config map[string]any
}

func generateCrush(t *testing.T, profile string) crushOutput {
	t.Helper()
	quietWarnings(t)
	t.Setenv("HOME", t.TempDir())
	agents, ctx, agentCtx := profileAgents(t, profile)
	crush, ok := agents["crush"]
	if !ok {
		t.Fatalf("profile %s has no crush agent", profile)
	}
	result, err := crush.Generate(ctx, agentCtx)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	out := crushOutput{files: result.FileMap}
	raw, err := os.ReadFile(result.FileMap["crush.json"])
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &out.config); err != nil {
		t.Fatal(err)
	}
	return out
}

func (o crushOutput) read(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile(o.files[name])
	if err != nil {
		t.Fatalf("failed to read %s: %v", name, err)
	}
	return string(raw)
}

func TestProfilesRegisterCrushAsAnAgent(t *testing.T) {
	for _, profile := range []string{"desktop", "work", "personal"} {
		agents, _, _ := profileAgents(t, profile)
		if _, ok := agents["crush"]; !ok {
			t.Errorf("%s: expected a crush agent", profile)
		}
	}
	agents, _, _ := profileAgents(t, "coder")
	if _, ok := agents["crush"]; ok {
		t.Error("coder must not have crush")
	}

	desktop := generateCrush(t, "desktop").read(t, "crushrc")
	personal := generateCrush(t, "personal").read(t, "crushrc")
	if strings.Contains(desktop, "homelab") || !strings.Contains(personal, "homelab") {
		t.Errorf("personal's crush must override desktop's:\ndesktop: %q\npersonal: %q", desktop, personal)
	}
}

func TestCrushExcludeEntriesExistInTheSharedPolicy(t *testing.T) {
	for _, profile := range []string{"desktop", "work", "personal"} {
		_, _, agentCtx := profileAgents(t, profile)
		merged := slices.Clone(data.AgentPolicy().AllowedBashCommands)
		for _, ac := range agentCtx.AgentConfigs {
			merged = append(merged, ac.AllowedBashCommands...)
		}
		for _, entry := range data.CrushOptions().Exclude {
			if !slices.Contains(merged, entry) {
				t.Errorf("%s: Exclude entry %q is not in the shared policy, so it no longer excludes anything", profile, entry)
			}
		}
	}
}

func TestCrushOptionsNarrowTheSharedPolicy(t *testing.T) {
	opts := data.CrushOptions()
	if !slices.Contains(opts.Exclude, "task:*") {
		t.Error("task:* would allow task run -- sync and must be excluded")
	}
	if !slices.Equal(opts.ExtraAllowed, []string{"task build", "task test", "task lint", "task fmt"}) {
		t.Errorf("unexpected extra allowed commands: %v", opts.ExtraAllowed)
	}
}

func TestClaudeAndCrushShareOnePolicy(t *testing.T) {
	policy := data.AgentPolicy()
	claudeOpts := data.ClaudeOptions()
	crushOpts := data.CrushOptions()

	if !slices.Equal(claudeOpts.AllowedBashCommands, policy.AllowedBashCommands) || !slices.Equal(claudeOpts.DeniedBashCommands, policy.DeniedBashCommands) {
		t.Error("claude options must carry the shared policy lists unchanged")
	}
	if !slices.Equal(crushOpts.Policy.AllowedBashCommands, policy.AllowedBashCommands) || !slices.Equal(crushOpts.Policy.DeniedBashCommands, policy.DeniedBashCommands) {
		t.Error("crush options must carry the shared policy lists unchanged")
	}

	out := generateCrush(t, "desktop")
	script := out.read(t, "hooks/crush-permissions.sh")
	for _, entry := range policy.AllowedBashCommands {
		if slices.Contains(crushOpts.Exclude, entry) {
			continue
		}
		cmd := strings.TrimSuffix(entry, ":*")
		if !strings.Contains(script, "\""+cmd+"\"") {
			t.Errorf("shared allow entry %q is missing from the crush hook", entry)
		}
	}
	for _, entry := range policy.DeniedBashCommands {
		if !strings.Contains(script, "\""+strings.TrimSuffix(entry, ":*")+"\"") {
			t.Errorf("shared deny entry %q is missing from the crush hook", entry)
		}
	}
}

func TestMcpServersReachCrushPerProfile(t *testing.T) {
	servers := func(profile string) map[string]any {
		mcp, _ := generateCrush(t, profile).config["mcp"].(map[string]any)
		return mcp
	}
	personalOnly := []string{"homeassistant", "zoo", "bambuddy-local"}

	for _, profile := range []string{"desktop", "work", "personal"} {
		mcp := servers(profile)
		if mcp["kubernetes"] == nil {
			t.Errorf("%s: expected the kubernetes server from the kubernetes app", profile)
		}
		for _, name := range personalOnly {
			if (mcp[name] != nil) != (profile == "personal") {
				t.Errorf("%s: unexpected presence of %s", profile, name)
			}
		}
	}

	if len(data.CrushOptions().Policy.UserMcpServers) != 0 {
		t.Error("the shared servers must reach crush on personal only")
	}
	for _, name := range personalOnly {
		if _, ok := data.PersonalCrushOptions().Policy.UserMcpServers[name]; !ok {
			t.Errorf("personal crush options missing %q", name)
		}
	}
}

func TestCrushSafeCommandsAreTheFourTaskLines(t *testing.T) {
	perms, _ := generateCrush(t, "desktop").config["permissions"].(map[string]any)
	safe, _ := perms["safe_commands"].([]any)
	want := []any{"task build", "task test", "task lint", "task fmt"}
	if !slices.Equal(safe, want) {
		t.Errorf("unexpected safe_commands: %v", safe)
	}
}

type realHook struct {
	script string
	root   string
	home   string
}

func newRealHook(t *testing.T, profile string) realHook {
	t.Helper()
	out := generateCrush(t, profile)
	resolve := func(dir string) string {
		real, err := filepath.EvalSymlinks(dir)
		if err != nil {
			t.Fatal(err)
		}
		return real
	}
	h := realHook{script: out.files["hooks/crush-permissions.sh"], root: resolve(t.TempDir()), home: resolve(t.TempDir())}
	if err := os.MkdirAll(filepath.Join(h.root, "utena"), 0o755); err != nil {
		t.Fatal(err)
	}
	return h
}

func (h realHook) bash(t *testing.T, command string) string {
	t.Helper()
	cmd := exec.Command("/bin/sh", h.script)
	cmd.Env = []string{"PATH=/usr/bin:/bin", "HOME=" + h.home, "CRUSH_CWD=" + h.root, "CRUSH_TOOL_NAME=bash", "CRUSH_TOOL_INPUT_COMMAND=" + command}
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("hook failed for %q: %v", command, err)
	}
	return string(out)
}

func TestRealPolicyHook(t *testing.T) {
	for _, profile := range []string{"desktop", "work", "personal"} {
		h := newRealHook(t, profile)
		utena := filepath.Join(h.root, "utena")

		allow := []string{
			"gh pr view 12 --json state",
			"gh pr diff 12",
			"gh pr status",
			"gh issue list",
			"gh issue view 3",
			"gh repo view",
			"gh run watch 1",
			"git --version",
			"go build ./...",
			"go vet ./...",
			"go mod tidy",
			"brew --prefix",
		}
		switch profile {
		case "work":
			allow = append(allow, "acli jira workitem view ABC-1", "acli jira workitem search --jql ABC")
		case "personal":
			allow = append(allow, "swift build")
		}
		for _, command := range allow {
			if got := h.bash(t, command); got != allowJSON {
				t.Errorf("%s: %q: expected allow, got %q", profile, command, got)
			}
		}

		silent := []string{
			"task build",
			"task run -- sync",
			"npm install",
			"npx nx build",
			"git push",
			"git stash drop",
			"git ls-remote origin",
			"git status",
			"git diff --ext-diff",
			"gh pr create",
			"gh api x",
			"go build -o /usr/local/bin/x",
			"go build -toolexec ./x ./...",
			"go vet -vettool=./x",
		}
		for _, command := range silent {
			if got := h.bash(t, command); got != "" {
				t.Errorf("%s: %q: expected silence, got %q", profile, command, got)
			}
		}

		for _, command := range []string{"aws s3 ls", "cd utena && aws s3 ls", "AWS_PROFILE=prod aws s3 ls", "echo $(aws x)"} {
			if got := h.bash(t, command); got != denyJSON {
				t.Errorf("%s: %q: expected deny, got %q", profile, command, got)
			}
		}

		want := "{\"updated_input\":{\"command\":\"task build\",\"working_dir\":\"" + utena + "\"}}\n"
		if got := h.bash(t, "cd utena && task build"); got != want {
			t.Errorf("%s: unexpected rewrite %q", profile, got)
		}
	}
}
