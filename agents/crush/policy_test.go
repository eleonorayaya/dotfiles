package crush

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"slices"
	"strings"
	"testing"

	"github.com/eleonorayaya/shizuku/app"
)

func captureWarnings(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelWarn})))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return &buf
}

func sampleAgents() app.AgentContext {
	return app.AgentContext{AgentConfigs: []app.AgentConfig{{
		AllowedBashCommands: []string{
			"git --version:*",
			"git status:*",
			"git diff:*",
			"git stash:*",
			"git ls-remote:*",
			"gh pr view:*",
			"gh pr list:*",
			"go build:*",
			"go vet:*",
			"go mod tidy:*",
			"task:*",
			"npm install",
			"sudo ls",
			"xargs:*",
		},
	}}}
}

func sampleOptions() Options {
	return Options{
		Policy: app.AgentPolicy{
			AllowedBashCommands: []string{"brew --prefix:*", "npx nx:*"},
			DeniedBashCommands:  []string{"aws", "aws:*"},
		},
		Exclude:      []string{"task:*", "npx nx:*", "npm install", "git stash:*", "git ls-remote:*"},
		ExtraAllowed: []string{"task build", "task test"},
	}
}

func prefixTexts(tr translation) []string {
	out := []string{}
	for _, p := range tr.AllowPrefixes {
		out = append(out, p.Text)
	}
	return out
}

func TestTranslateSplitsExactAndPrefixEntries(t *testing.T) {
	tr, err := translate(sampleOptions().Policy, sampleAgents(), sampleOptions())
	if err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(tr.SafeCommands, []string{"task build", "task test"}) {
		t.Errorf("unexpected safe commands: %v", tr.SafeCommands)
	}
	want := []string{"brew --prefix", "git --version", "gh pr view", "gh pr list", "go build", "go vet", "go mod tidy"}
	if got := prefixTexts(tr); !slices.Equal(got, want) {
		t.Errorf("unexpected allow prefixes:\n got %v\nwant %v", got, want)
	}
	guards := map[string]string{}
	for _, p := range tr.AllowPrefixes {
		guards[p.Text] = p.Guard
	}
	if guards["git --version"] != "git" || guards["go build"] != "go" || guards["gh pr view"] != "none" {
		t.Errorf("unexpected guards: %v", guards)
	}
	if !slices.Equal(tr.DenyPrefixes, []string{"aws"}) {
		t.Errorf("unexpected deny prefixes: %v", tr.DenyPrefixes)
	}
}

func TestTranslateDropsEntriesCrushAlreadyJudges(t *testing.T) {
	tr, err := translate(sampleOptions().Policy, sampleAgents(), sampleOptions())
	if err != nil {
		t.Fatal(err)
	}
	for _, dropped := range []string{"git status", "git diff"} {
		if slices.Contains(prefixTexts(tr), dropped) || slices.Contains(tr.SafeCommands, dropped) {
			t.Errorf("%q is on crush's built-in safe list and must not reach the hook", dropped)
		}
	}
}

func TestTranslateDropsDangerousPrograms(t *testing.T) {
	warnings := captureWarnings(t)
	tr, err := translate(sampleOptions().Policy, sampleAgents(), sampleOptions())
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(tr.SafeCommands, "sudo ls") || slices.Contains(prefixTexts(tr), "xargs") {
		t.Errorf("dangerous-list programs must be dropped: %v %v", tr.SafeCommands, prefixTexts(tr))
	}
	for _, entry := range []string{"sudo ls", "xargs:*"} {
		if !strings.Contains(warnings.String(), entry) {
			t.Errorf("expected a warning naming %q, got %s", entry, warnings)
		}
	}
}

func TestTranslateAppliesExcludeAndExtraAllowed(t *testing.T) {
	opts := sampleOptions()
	opts.Exclude = nil
	opts.ExtraAllowed = nil
	tr, err := translate(opts.Policy, sampleAgents(), opts)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"task", "npx nx", "git stash", "git ls-remote"} {
		if !slices.Contains(prefixTexts(tr), want) {
			t.Errorf("without Exclude, %q should be a hook prefix", want)
		}
	}
	if !slices.Contains(tr.SafeCommands, "npm install") {
		t.Error("without Exclude, npm install should be a safe command")
	}
}

func TestTranslateSkipsInvalidAllowEntriesWithWarning(t *testing.T) {
	for _, entry := range []string{
		"gh api repos/*/pulls:*",
		"echo a;rm x",
		"echo $HOME",
		"echo 'x'",
		"echo \"x\"",
		"echo `x`",
		"echo a\nrm x",
		"-rf:*",
		"echo  two",
		"",
	} {
		warnings := captureWarnings(t)
		opts := sampleOptions()
		opts.ExtraAllowed = []string{entry}
		tr, err := translate(opts.Policy, app.AgentContext{}, opts)
		if err != nil {
			t.Errorf("%q: invalid allow entry must not fail: %v", entry, err)
			continue
		}
		cmd, _ := splitEntry(entry)
		if slices.Contains(tr.SafeCommands, cmd) || slices.Contains(prefixTexts(tr), cmd) {
			t.Errorf("%q: invalid entry was kept", entry)
		}
		if !strings.Contains(warnings.String(), "skipping") {
			t.Errorf("%q: expected a warning, got %q", entry, warnings)
		}
	}
}

func TestTranslateFailsOnInvalidDenyEntry(t *testing.T) {
	for _, entry := range []string{"aws;ls", "aws $x", "aws:*;ls", "-aws", "aws\nls", "aws/x", ""} {
		opts := sampleOptions()
		opts.Policy.DeniedBashCommands = []string{entry}
		if _, err := translate(opts.Policy, app.AgentContext{}, opts); err == nil {
			t.Errorf("%q: expected an error for an invalid deny entry", entry)
		}
	}
}

func TestTranslateMergesMcpServers(t *testing.T) {
	opts := sampleOptions()
	opts.Policy.UserMcpServers = map[string]map[string]any{
		"shared": {"type": "http", "url": "https://policy.example/mcp"},
		"clash":  {"type": "http", "url": "https://policy.example/clash"},
	}
	agents := app.AgentContext{AgentConfigs: []app.AgentConfig{{
		UserMcpServers: map[string]map[string]any{
			"clash": {"type": "stdio", "command": "app-server", "env": map[string]any{"TOKEN": "${TOKEN}"}},
		},
	}}}

	tr, err := translate(opts.Policy, agents, opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(tr.McpServers) != 2 || tr.McpServers["shared"]["url"] != "https://policy.example/mcp" {
		t.Errorf("unexpected servers: %v", tr.McpServers)
	}
	if tr.McpServers["clash"]["command"] != "app-server" {
		t.Errorf("app-level server should win a name clash: %v", tr.McpServers["clash"])
	}
	raw, err := json.Marshal(tr.config()["mcp"])
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "${TOKEN}") {
		t.Errorf("placeholders must be kept: %s", raw)
	}
}

func TestTranslateIgnoresFieldsCrushCannotExpress(t *testing.T) {
	base, err := translate(sampleOptions().Policy, sampleAgents(), sampleOptions())
	if err != nil {
		t.Fatal(err)
	}
	agents := sampleAgents()
	agents.AgentConfigs[0].Plugins = []string{"x@y"}
	agents.AgentConfigs[0].DefaultOffPlugins = []string{"x@y"}
	agents.AgentConfigs[0].SandboxAllowedDomains = []string{"example.com"}
	agents.AgentConfigs[0].SandboxAllowRead = []string{"~/r"}
	agents.AgentConfigs[0].SandboxAllowWrite = []string{"~/w"}
	agents.AgentConfigs[0].SandboxExcludedCommands = []string{"git push *"}
	agents.AgentConfigs[0].Hooks = []app.Hook{{Event: "PreToolUse", Matcher: "Bash", Command: "x"}}
	agents.AgentConfigs[0].BashCommandPrefix = "p"
	agents.AgentConfigs[0].ShellInitScripts = []string{"eval x"}
	agents.AgentConfigs[0].AllowedToolPermissions = []string{"Read(//tmp/**)"}

	got, err := translate(sampleOptions().Policy, agents, sampleOptions())
	if err != nil {
		t.Fatal(err)
	}
	a, _ := json.Marshal(base.config())
	b, _ := json.Marshal(got.config())
	if string(a) != string(b) || !slices.Equal(prefixTexts(base), prefixTexts(got)) {
		t.Errorf("fields without a crush target changed the output:\n%s\n%s", a, b)
	}
}

func hasKey(v any, match func(string) bool) bool {
	switch x := v.(type) {
	case map[string]any:
		for k, child := range x {
			if match(k) || hasKey(child, match) {
				return true
			}
		}
	case []any:
		for _, child := range x {
			if hasKey(child, match) {
				return true
			}
		}
	}
	return false
}

func TestConfigNeverAllowsWholeToolsOrYolo(t *testing.T) {
	tr, err := translate(sampleOptions().Policy, sampleAgents(), sampleOptions())
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(tr.config())
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	if hasKey(decoded, func(k string) bool { return k == "allowed_tools" }) {
		t.Error("allowed_tools must never be written")
	}
	if hasKey(decoded, func(k string) bool { return strings.Contains(strings.ToLower(k), "yolo") }) {
		t.Error("no key may mention yolo")
	}
}

func digest(list []string) string {
	sum := sha256.Sum256([]byte(strings.Join(list, "\n")))
	return hex.EncodeToString(sum[:])
}

func TestMirroredCrushListsArePinned(t *testing.T) {
	if crushVersion != "v0.104.0" {
		t.Fatalf("lists were copied from crush v0.104.0, constant says %s: re-check both lists", crushVersion)
	}
	if got := digest(dangerous); got != "6057840d0af65cb655ca388b5ff917d1db20f03955159a94844007d0d13965cb" {
		t.Errorf("dangerous list changed (sha256 %s): re-copy it from crush's defaultBlockedCommands", got)
	}
	if got := digest(builtinSafe); got != "75af130d0927896c15c1ecb09e1ed3ab4adc77806aee9b98101964cb59bc6a6b" {
		t.Errorf("builtinSafe list changed (sha256 %s): re-copy it from crush's safeCommands", got)
	}
}
