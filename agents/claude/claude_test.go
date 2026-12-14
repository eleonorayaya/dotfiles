package claude

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/eleonorayaya/shizuku/app"
	"github.com/eleonorayaya/shizuku/styles"
	"github.com/eleonorayaya/shizuku/util"
)

func testOptions() Options {
	return Options{
		Marketplaces: map[string]app.Marketplace{
			"test-marketplace": {Repo: "example/test-marketplace"},
		},
		AlwaysOnPlugins:       []string{"always-on@test-marketplace"},
		SandboxAllowedDomains: []string{"default.example.com"},
		SandboxAllowWrite:     []string{"~/default-path"},
	}
}

func TestCollectPluginsEmptyContext(t *testing.T) {
	opts := testOptions()
	a := New(opts)
	ctx := app.AgentContext{}

	plugins := a.collectPlugins(ctx)

	for _, p := range opts.AlwaysOnPlugins {
		if !contains(plugins, p) {
			t.Errorf("expected always-on plugin %q to be present", p)
		}
	}

	if len(plugins) != len(opts.AlwaysOnPlugins) {
		t.Errorf("expected %d plugins, got %d", len(opts.AlwaysOnPlugins), len(plugins))
	}
}

func TestCollectPluginsWithRustConfig(t *testing.T) {
	a := New(testOptions())
	ctx := app.AgentContext{
		AgentConfigs: []app.AgentConfig{
			{Plugins: []string{"rust-analyzer-lsp@claude-plugins-official"}},
		},
	}

	plugins := a.collectPlugins(ctx)

	if !contains(plugins, "rust-analyzer-lsp@claude-plugins-official") {
		t.Error("expected rust-analyzer-lsp to be present when rust config provided")
	}
	if contains(plugins, "gopls-lsp@claude-plugins-official") {
		t.Error("expected gopls-lsp to be absent when go config not provided")
	}
}

func TestCollectPluginsAggregatesAllConfigs(t *testing.T) {
	opts := testOptions()
	a := New(opts)
	ctx := app.AgentContext{
		AgentConfigs: []app.AgentConfig{
			{Plugins: []string{"gopls-lsp@claude-plugins-official", "charm-dev@charm-dev-skills"}},
			{Plugins: []string{"rust-analyzer-lsp@claude-plugins-official"}},
			{Plugins: []string{"lua-lsp@claude-plugins-official"}},
		},
	}

	plugins := a.collectPlugins(ctx)

	expected := []string{
		"gopls-lsp@claude-plugins-official",
		"charm-dev@charm-dev-skills",
		"rust-analyzer-lsp@claude-plugins-official",
		"lua-lsp@claude-plugins-official",
	}
	for _, p := range expected {
		if !contains(plugins, p) {
			t.Errorf("expected plugin %q to be present", p)
		}
	}

	expectedCount := len(opts.AlwaysOnPlugins) + len(expected)
	if len(plugins) != expectedCount {
		t.Errorf("expected %d plugins, got %d", expectedCount, len(plugins))
	}
}

func TestCollectSandboxDomainsAggregates(t *testing.T) {
	opts := testOptions()
	a := New(opts)
	ctx := app.AgentContext{
		AgentConfigs: []app.AgentConfig{
			{SandboxAllowedDomains: []string{"crates.io"}},
			{SandboxAllowedDomains: []string{"registry.npmjs.org"}},
		},
	}

	domains := a.collectSandboxDomains(ctx)

	if !contains(domains, "crates.io") {
		t.Error("expected crates.io to be present")
	}
	if !contains(domains, "registry.npmjs.org") {
		t.Error("expected registry.npmjs.org to be present")
	}
	for _, d := range opts.SandboxAllowedDomains {
		if !contains(domains, d) {
			t.Errorf("expected default domain %q to be present", d)
		}
	}
}

func TestMergeSandboxKeepsAServerHostOnceAcrossSyncs(t *testing.T) {
	a := New(testOptions())
	ctx := app.AgentContext{
		AgentConfigs: []app.AgentConfig{
			{SandboxAllowedDomains: []string{"server.example"}},
		},
	}

	sync := func(settings map[string]any) []string {
		settings["sandbox"] = a.mergeSandbox(settings, ctx)
		network := settings["sandbox"].(map[string]any)["network"].(map[string]any)
		var out []string
		for _, d := range network["allowedDomains"].([]any) {
			out = append(out, d.(string))
		}
		return out
	}

	cases := map[string]map[string]any{
		"host already listed": {"sandbox": map[string]any{"network": map[string]any{
			"allowedDomains": []any{"other.example", "server.example"},
		}}},
		"host not yet listed": {"sandbox": map[string]any{"network": map[string]any{
			"allowedDomains": []any{"other.example"},
		}}},
	}
	for name, settings := range cases {
		t.Run(name, func(t *testing.T) {
			first := slices.Clone(sync(settings))
			second := sync(settings)

			if !slices.Equal(first, second) {
				t.Errorf("second merge changed the list: %v then %v", first, second)
			}
			if !slices.Contains(second, "other.example") {
				t.Errorf("an existing entry was dropped: %v", second)
			}
			if got := len(second) - len(slices.DeleteFunc(slices.Clone(second), func(d string) bool { return d == "server.example" })); got != 1 {
				t.Errorf("server.example appears %d times in %v", got, second)
			}
		})
	}
}

func TestCollectSandboxWriteAggregates(t *testing.T) {
	opts := testOptions()
	a := New(opts)
	ctx := app.AgentContext{
		AgentConfigs: []app.AgentConfig{
			{SandboxAllowWrite: []string{"~/.cargo"}},
			{SandboxAllowWrite: []string{"~/.npm"}},
		},
	}

	paths := a.collectSandboxWrite(ctx)

	if !contains(paths, "~/.cargo") {
		t.Error("expected ~/.cargo to be present")
	}
	if !contains(paths, "~/.npm") {
		t.Error("expected ~/.npm to be present")
	}
	for _, p := range opts.SandboxAllowWrite {
		if !contains(paths, p) {
			t.Errorf("expected default path %q to be present", p)
		}
	}
}

func TestCollectDisabledMcpServersAggregates(t *testing.T) {
	opts := testOptions()
	opts.DisabledMcpJsonServers = []string{"opts-server"}
	a := New(opts)
	ctx := app.AgentContext{
		AgentConfigs: []app.AgentConfig{
			{DisabledMcpJsonServers: []string{"notion"}},
			{DisabledMcpJsonServers: []string{"notion"}},
		},
	}

	servers := a.collectDisabledMcpServers(ctx)

	if !contains(servers, "opts-server") {
		t.Error("expected opts-server to be present")
	}
	if !contains(servers, "notion") {
		t.Error("expected notion to be present")
	}
	if len(servers) != 2 {
		t.Errorf("expected 2 deduped servers, got %d: %v", len(servers), servers)
	}
}

func TestMergeSettingsWritesDisabledMcpServers(t *testing.T) {
	a := New(testOptions())
	ctx := app.AgentContext{
		AgentConfigs: []app.AgentConfig{
			{DisabledMcpJsonServers: []string{"notion"}},
		},
	}

	outDir := t.TempDir()
	resultPath, err := a.mergeSettings(outDir, styles.Theme{}, ctx)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	data, err := os.ReadFile(resultPath)
	if err != nil {
		t.Fatalf("failed to read output: %v", err)
	}

	var settings map[string]any
	if err := json.Unmarshal(data, &settings); err != nil {
		t.Fatalf("failed to parse output: %v", err)
	}

	disabled, ok := settings["disabledMcpjsonServers"].([]any)
	if !ok {
		t.Fatal("expected disabledMcpjsonServers to be a slice")
	}
	found := false
	for _, d := range disabled {
		if s, _ := d.(string); s == "notion" {
			found = true
		}
	}
	if !found {
		t.Errorf("expected disabledMcpjsonServers to contain notion, got %v", disabled)
	}
}

func TestMergeSettingsOmitsDisabledMcpServersWhenEmpty(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	a := New(testOptions())

	outDir := t.TempDir()
	resultPath, err := a.mergeSettings(outDir, styles.Theme{}, app.AgentContext{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	data, err := os.ReadFile(resultPath)
	if err != nil {
		t.Fatalf("failed to read output: %v", err)
	}

	var settings map[string]any
	if err := json.Unmarshal(data, &settings); err != nil {
		t.Fatalf("failed to parse output: %v", err)
	}

	if v, exists := settings["disabledMcpjsonServers"]; exists {
		t.Errorf("expected disabledMcpjsonServers to be omitted when empty, got %#v", v)
	}
}

func TestMergeSettingsMarketplaces(t *testing.T) {
	opts := testOptions()
	a := New(opts)
	ctx := app.AgentContext{}

	t.Run("adds all desired marketplaces", func(t *testing.T) {
		outDir := t.TempDir()

		result, err := a.mergeSettings(outDir, styles.Theme{}, ctx)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		data, err := os.ReadFile(result)
		if err != nil {
			t.Fatalf("failed to read output: %v", err)
		}

		var settings map[string]any
		if err := json.Unmarshal(data, &settings); err != nil {
			t.Fatalf("failed to parse output: %v", err)
		}

		marketplaces, ok := settings["extraKnownMarketplaces"].(map[string]any)
		if !ok {
			t.Fatal("expected extraKnownMarketplaces to be a map")
		}

		for name, src := range opts.Marketplaces {
			entry, exists := marketplaces[name]
			if !exists {
				t.Errorf("expected marketplace %q to be present", name)
				continue
			}
			entryMap, ok := entry.(map[string]any)
			if !ok {
				t.Errorf("expected marketplace %q to be a map", name)
				continue
			}
			source, ok := entryMap["source"].(map[string]any)
			if !ok {
				t.Errorf("expected marketplace %q source to be a map", name)
				continue
			}
			if source["repo"] != src.Repo {
				t.Errorf("expected marketplace %q repo to be %q, got %q", name, src.Repo, source["repo"])
			}
		}
	})

	t.Run("marketplace count matches desired", func(t *testing.T) {
		outDir := t.TempDir()

		result, err := a.mergeSettings(outDir, styles.Theme{}, ctx)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		data, err := os.ReadFile(result)
		if err != nil {
			t.Fatalf("failed to read output: %v", err)
		}

		var settings map[string]any
		if err := json.Unmarshal(data, &settings); err != nil {
			t.Fatalf("failed to parse output: %v", err)
		}

		marketplaces, ok := settings["extraKnownMarketplaces"].(map[string]any)
		if !ok {
			t.Fatal("expected extraKnownMarketplaces to be a map")
		}

		if len(marketplaces) < len(opts.Marketplaces) {
			t.Errorf("expected at least %d marketplaces, got %d", len(opts.Marketplaces), len(marketplaces))
		}
	})
}

func TestMergeSettingsWritesAllowedDomainsAndStripsLegacyKey(t *testing.T) {
	fakeHome := t.TempDir()
	t.Setenv("HOME", fakeHome)

	if err := os.MkdirAll(filepath.Join(fakeHome, ".claude"), 0o755); err != nil {
		t.Fatalf("failed to create fake .claude dir: %v", err)
	}
	legacy := []byte(`{"sandbox":{"network":{"allowedHosts":["legacy.example.com"]}}}`)
	if err := os.WriteFile(filepath.Join(fakeHome, ".claude", "settings.json"), legacy, 0o644); err != nil {
		t.Fatalf("failed to write fake settings.json: %v", err)
	}

	opts := testOptions()
	a := New(opts)
	ctx := app.AgentContext{
		AgentConfigs: []app.AgentConfig{
			{SandboxAllowedDomains: []string{"crates.io"}},
		},
	}

	outDir := t.TempDir()
	result, err := a.mergeSettings(outDir, styles.Theme{}, ctx)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	data, err := os.ReadFile(result)
	if err != nil {
		t.Fatalf("failed to read output: %v", err)
	}

	var settings map[string]any
	if err := json.Unmarshal(data, &settings); err != nil {
		t.Fatalf("failed to parse output: %v", err)
	}

	sandbox, ok := settings["sandbox"].(map[string]any)
	if !ok {
		t.Fatal("expected sandbox to be a map")
	}
	network, ok := sandbox["network"].(map[string]any)
	if !ok {
		t.Fatal("expected sandbox.network to be a map")
	}

	if _, hasLegacy := network["allowedHosts"]; hasLegacy {
		t.Error("legacy sandbox.network.allowedHosts key must be stripped on write")
	}

	domains, ok := network["allowedDomains"].([]any)
	if !ok {
		t.Fatal("expected sandbox.network.allowedDomains to be a slice")
	}
	for _, want := range []string{"crates.io", "default.example.com", "legacy.example.com"} {
		found := false
		for _, d := range domains {
			if s, _ := d.(string); s == want {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("expected sandbox.network.allowedDomains to contain %q, got %v", want, domains)
		}
	}
}

func contains(slice []string, item string) bool {
	return slices.Contains(slice, item)
}

func TestMergeHooksAddsNewHook(t *testing.T) {
	result := mergeHooks(nil, []app.Hook{
		{Event: "PreToolUse", Matcher: "Bash", Command: "rtk hook claude"},
	})

	entries, ok := result["PreToolUse"].([]any)
	if !ok || len(entries) != 1 {
		t.Fatalf("expected one PreToolUse entry, got %#v", result["PreToolUse"])
	}
	entry := entries[0].(map[string]any)
	if entry["matcher"] != "Bash" {
		t.Errorf("expected matcher Bash, got %v", entry["matcher"])
	}
	commands := entry["hooks"].([]any)
	if len(commands) != 1 {
		t.Fatalf("expected one command hook, got %d", len(commands))
	}
	cmd := commands[0].(map[string]any)
	if cmd["type"] != "command" || cmd["command"] != "rtk hook claude" {
		t.Errorf("unexpected command hook: %#v", cmd)
	}
}

func TestMergeHooksPreservesExistingAndDedupes(t *testing.T) {
	existing := map[string]any{
		"PreToolUse": []any{
			map[string]any{
				"matcher": "Bash",
				"hooks": []any{
					map[string]any{"type": "command", "command": "rtk hook claude"},
				},
			},
		},
	}

	result := mergeHooks(existing, []app.Hook{
		{Event: "PreToolUse", Matcher: "Bash", Command: "rtk hook claude"},
		{Event: "PreToolUse", Matcher: "Bash", Command: "other-hook"},
		{Event: "Stop", Matcher: "", Command: "stop-hook"},
	})

	preEntries := result["PreToolUse"].([]any)
	if len(preEntries) != 1 {
		t.Fatalf("expected one Bash matcher entry, got %d", len(preEntries))
	}
	commands := preEntries[0].(map[string]any)["hooks"].([]any)
	if len(commands) != 2 {
		t.Fatalf("expected 2 deduped commands, got %d", len(commands))
	}

	stopEntries := result["Stop"].([]any)
	if len(stopEntries) != 1 {
		t.Fatalf("expected one Stop entry, got %d", len(stopEntries))
	}
}

func TestCollectAllowedCommandsWrapsBashCommands(t *testing.T) {
	a := New(testOptions())
	ctx := app.AgentContext{
		AgentConfigs: []app.AgentConfig{
			{AllowedBashCommands: []string{"git add:*", "git status:*"}},
		},
	}

	cmds := a.collectAllowedCommands(ctx)

	for _, want := range []string{"Bash(git add:*)", "Bash(git status:*)"} {
		if !contains(cmds, want) {
			t.Errorf("expected %q to be present", want)
		}
	}
}

func TestCollectAllowedCommandsAllowsSafeBashCommands(t *testing.T) {
	a := New(testOptions())
	ctx := app.AgentContext{
		AgentConfigs: []app.AgentConfig{
			{SafeBashCommands: []string{"git show:*", "task build"}},
		},
	}

	cmds := a.collectAllowedCommands(ctx)

	for _, want := range []string{"Bash(git show:*)", "Bash(task build)"} {
		if !contains(cmds, want) {
			t.Errorf("expected %q to be present", want)
		}
	}
}

func TestCollectAllowedCommandsPassesThroughToolPermissions(t *testing.T) {
	a := New(testOptions())
	ctx := app.AgentContext{
		AgentConfigs: []app.AgentConfig{
			{AllowedToolPermissions: []string{"Read(//tmp/**)", "Skill(task)"}},
		},
	}

	cmds := a.collectAllowedCommands(ctx)

	for _, want := range []string{"Read(//tmp/**)", "Skill(task)"} {
		if !contains(cmds, want) {
			t.Errorf("expected %q to be present unchanged", want)
		}
	}
}

func TestCollectAllowedCommandsBaselineAlwaysPresent(t *testing.T) {
	a := New(testOptions())
	ctx := app.AgentContext{}

	cmds := a.collectAllowedCommands(ctx)

	if !contains(cmds, "mcp__ide__getDiagnostics") {
		t.Error("expected baseline mcp__ide__getDiagnostics to always be present")
	}
}

func TestCollectAllowedCommandsWithBashPrefix(t *testing.T) {
	a := New(testOptions())
	ctx := app.AgentContext{
		AgentConfigs: []app.AgentConfig{
			{AllowedBashCommands: []string{"git add:*", "grep:*"}},
			{BashCommandPrefix: "rtk"},
		},
	}

	cmds := a.collectAllowedCommands(ctx)

	for _, want := range []string{
		"Bash(git add:*)", "Bash(rtk git add:*)",
		"Bash(grep:*)", "Bash(rtk grep:*)",
	} {
		if !contains(cmds, want) {
			t.Errorf("expected %q to be present", want)
		}
	}
}

func TestCollectAllowedCommandsPrefixDoesNotApplyToToolPermissions(t *testing.T) {
	a := New(testOptions())
	ctx := app.AgentContext{
		AgentConfigs: []app.AgentConfig{
			{AllowedToolPermissions: []string{"Read(//tmp/**)"}},
			{BashCommandPrefix: "rtk"},
		},
	}

	cmds := a.collectAllowedCommands(ctx)

	if !contains(cmds, "Read(//tmp/**)") {
		t.Error("expected Read(//tmp/**) to be present")
	}
	if contains(cmds, "Bash(rtk Read(//tmp/**)") {
		t.Error("prefix must not be applied to tool permissions")
	}
}

func TestCollectAllowedCommandsMergesOptsAndAgentConfigs(t *testing.T) {
	opts := testOptions()
	opts.AllowedBashCommands = []string{"grep:*"}
	opts.AllowedToolPermissions = []string{"Write(//tmp/**)"}
	a := New(opts)
	ctx := app.AgentContext{
		AgentConfigs: []app.AgentConfig{
			{AllowedBashCommands: []string{"git status:*"}},
		},
	}

	cmds := a.collectAllowedCommands(ctx)

	for _, want := range []string{"Bash(grep:*)", "Bash(git status:*)", "Write(//tmp/**)"} {
		if !contains(cmds, want) {
			t.Errorf("expected %q to be present", want)
		}
	}
}

func TestCollectBashPrefixesDedupes(t *testing.T) {
	ctx := app.AgentContext{
		AgentConfigs: []app.AgentConfig{
			{BashCommandPrefix: "rtk"},
			{BashCommandPrefix: "rtk"},
			{BashCommandPrefix: ""},
		},
	}

	prefixes := collectBashPrefixes(ctx)

	if len(prefixes) != 1 {
		t.Errorf("expected 1 unique prefix, got %d: %v", len(prefixes), prefixes)
	}
	if prefixes[0] != "rtk" {
		t.Errorf("expected prefix rtk, got %q", prefixes[0])
	}
}

func TestMergeSettingsHooksFromAgentConfig(t *testing.T) {
	a := New(testOptions())
	ctx := app.AgentContext{
		AgentConfigs: []app.AgentConfig{
			{Hooks: []app.Hook{{Event: "PreToolUse", Matcher: "Bash", Command: "rtk hook claude"}}},
		},
	}

	outDir := t.TempDir()
	resultPath, err := a.mergeSettings(outDir, styles.Theme{}, ctx)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	data, err := os.ReadFile(resultPath)
	if err != nil {
		t.Fatalf("failed to read output: %v", err)
	}

	var settings map[string]any
	if err := json.Unmarshal(data, &settings); err != nil {
		t.Fatalf("failed to parse output: %v", err)
	}

	hooks, ok := settings["hooks"].(map[string]any)
	if !ok {
		t.Fatal("expected hooks to be a map")
	}
	pre, ok := hooks["PreToolUse"].([]any)
	if !ok || len(pre) == 0 {
		t.Fatal("expected PreToolUse entry from agent config")
	}
	matched := false
	for _, entry := range pre {
		entryMap, ok := entry.(map[string]any)
		if !ok {
			continue
		}
		if entryMap["matcher"] != "Bash" {
			continue
		}
		commandHooks, _ := entryMap["hooks"].([]any)
		for _, ch := range commandHooks {
			chMap, _ := ch.(map[string]any)
			if chMap["command"] == "rtk hook claude" {
				matched = true
			}
		}
	}
	if !matched {
		t.Errorf("expected rtk hook claude to be merged into settings, got %#v", hooks)
	}
}

func TestCollectDeniedCommandsWrapsBashCommands(t *testing.T) {
	opts := testOptions()
	opts.DeniedBashCommands = []string{"aws", "aws:*"}
	a := New(opts)

	cmds := a.collectDeniedCommands()

	for _, want := range []string{"Bash(aws)", "Bash(aws:*)"} {
		if !contains(cmds, want) {
			t.Errorf("expected %q to be present", want)
		}
	}
}

func TestCollectDeniedCommandsEmpty(t *testing.T) {
	a := New(testOptions())

	cmds := a.collectDeniedCommands()

	if len(cmds) != 0 {
		t.Errorf("expected no denied commands, got %d: %v", len(cmds), cmds)
	}
}

func TestMergeSettingsWritesDeniedCommands(t *testing.T) {
	opts := testOptions()
	opts.DeniedBashCommands = []string{"aws", "aws:*"}
	a := New(opts)

	outDir := t.TempDir()
	resultPath, err := a.mergeSettings(outDir, styles.Theme{}, app.AgentContext{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	data, err := os.ReadFile(resultPath)
	if err != nil {
		t.Fatalf("failed to read output: %v", err)
	}

	var settings map[string]any
	if err := json.Unmarshal(data, &settings); err != nil {
		t.Fatalf("failed to parse output: %v", err)
	}

	permissions, ok := settings["permissions"].(map[string]any)
	if !ok {
		t.Fatal("expected permissions to be a map")
	}
	denyRaw, ok := permissions["deny"].([]any)
	if !ok {
		t.Fatal("expected permissions.deny to be a slice")
	}
	deny := make([]string, 0, len(denyRaw))
	for _, entry := range denyRaw {
		if s, ok := entry.(string); ok {
			deny = append(deny, s)
		}
	}
	for _, want := range []string{"Bash(aws)", "Bash(aws:*)"} {
		if !contains(deny, want) {
			t.Errorf("expected %q in permissions.deny, got %v", want, deny)
		}
	}
}

func TestModPluginIDDefaultsMarketplaceToName(t *testing.T) {
	if got := (app.Mod{Name: "prismantis"}).PluginID(); got != "prismantis@prismantis" {
		t.Errorf("expected prismantis@prismantis, got %q", got)
	}
	if got := (app.Mod{Name: "foo", Marketplace: "bar"}).PluginID(); got != "foo@bar" {
		t.Errorf("expected foo@bar, got %q", got)
	}
}

func TestCollectPluginsIncludesMods(t *testing.T) {
	opts := testOptions()
	opts.Mods = []app.Mod{{Name: "test-mod", Repo: "example/test-mod"}}
	a := New(opts)

	plugins := a.collectPlugins(app.AgentContext{})

	if !contains(plugins, "test-mod@test-mod") {
		t.Errorf("expected mod plugin to be enabled, got %v", plugins)
	}
}

func TestCollectMarketplacesIncludesMods(t *testing.T) {
	opts := testOptions()
	opts.Mods = []app.Mod{
		{Name: "test-mod", Repo: "example/test-mod"},
		{Name: "other-mod", Marketplace: "test-marketplace", Repo: "example/ignored"},
	}
	a := New(opts)

	marketplaces := a.collectMarketplaces(app.AgentContext{})

	if got := marketplaces["test-mod"]; got.Repo != "example/test-mod" {
		t.Errorf("expected test-mod marketplace from mod repo, got %+v", got)
	}
	if got := marketplaces["test-marketplace"]; got.Repo != "example/test-marketplace" {
		t.Errorf("expected explicit marketplace to win over mod, got %+v", got)
	}
}

func TestMergePluginConfigsSetsDeclaredOptionsAndPreservesOthers(t *testing.T) {
	existing := map[string]any{
		"other@market": map[string]any{"options": map[string]any{"a": 1}},
		"test-mod@test-mod": map[string]any{
			"options": map[string]any{"theme": "nord", "clock": "24h"},
			"extra":   "kept",
		},
	}
	mods := []app.Mod{
		{Name: "test-mod", Options: map[string]any{"theme": "dracula"}},
		{Name: "no-options"},
	}

	merged := mergePluginConfigs(existing, mods, styles.Theme{})

	entry := merged["test-mod@test-mod"].(map[string]any)
	options := entry["options"].(map[string]any)
	if options["theme"] != "dracula" {
		t.Errorf("expected theme to be overridden, got %v", options["theme"])
	}
	if options["clock"] != "24h" {
		t.Errorf("expected unmanaged option to be preserved, got %v", options["clock"])
	}
	if entry["extra"] != "kept" {
		t.Errorf("expected sibling key to be preserved, got %v", entry["extra"])
	}
	if _, ok := merged["other@market"]; !ok {
		t.Error("expected other plugin config to be preserved")
	}
	if _, ok := merged["no-options@no-options"]; ok {
		t.Error("expected mod without options to be skipped")
	}
}

func TestMergeSettingsWritesMods(t *testing.T) {
	opts := testOptions()
	opts.Mods = []app.Mod{{Name: "test-mod", Repo: "example/test-mod", Options: map[string]any{"theme": "nord"}}}
	a := New(opts)

	result, err := a.mergeSettings(t.TempDir(), styles.Theme{}, app.AgentContext{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	data, err := os.ReadFile(result)
	if err != nil {
		t.Fatalf("failed to read output: %v", err)
	}

	var settings map[string]any
	if err := json.Unmarshal(data, &settings); err != nil {
		t.Fatalf("failed to parse output: %v", err)
	}

	plugins := settings["enabledPlugins"].(map[string]any)
	if plugins["test-mod@test-mod"] != true {
		t.Error("expected mod to be enabled")
	}

	marketplaces := settings["extraKnownMarketplaces"].(map[string]any)
	if _, ok := marketplaces["test-mod"]; !ok {
		t.Error("expected mod marketplace to be registered")
	}

	pluginConfigs := settings["pluginConfigs"].(map[string]any)
	options := pluginConfigs["test-mod@test-mod"].(map[string]any)["options"].(map[string]any)
	if options["theme"] != "nord" {
		t.Errorf("expected mod options to be written, got %v", options)
	}
}

func TestMergePluginConfigsUsesThemeOptionsWithExplicitOverride(t *testing.T) {
	theme := styles.Theme{Type: "dark", Colors: styles.ThemeColors{Accent: "#e6537a", Link: "#a87bb7"}}
	mods := []app.Mod{{
		Name:    "test-mod",
		Options: map[string]any{"linkColor": "#ffffff"},
		ThemeOptions: func(th styles.Theme) map[string]any {
			return map[string]any{"accentColor": th.Colors.Accent, "linkColor": th.Colors.Link}
		},
	}}

	merged := mergePluginConfigs(nil, mods, theme)

	options := merged["test-mod@test-mod"].(map[string]any)["options"].(map[string]any)
	if options["accentColor"] != "#e6537a" {
		t.Errorf("expected theme-derived accent, got %v", options["accentColor"])
	}
	if options["linkColor"] != "#ffffff" {
		t.Errorf("expected explicit option to override theme, got %v", options["linkColor"])
	}
}

func TestPillFooterThemeOptions(t *testing.T) {
	theme := styles.Theme{Colors: styles.ThemeColors{PrimaryVariant: "#c8306a", SurfaceBorder: "#eebccc"}}

	options := PillFooter(PillFooterOptions{}).ResolveOptions(theme)

	if options["heartColor"] != "#c8306a" {
		t.Errorf("expected hearts from primary variant, got %v", options["heartColor"])
	}
	if options["emptyHeartColor"] != "#eebccc" {
		t.Errorf("expected empty hearts from surface border, got %v", options["emptyHeartColor"])
	}
	if _, ok := options["modelText"]; ok {
		t.Error("expected empty theme colors to be omitted")
	}
	if PillFooter(PillFooterOptions{}).PluginID() != "pill-footer@eleonorayaya-claude-code" {
		t.Errorf("unexpected plugin id %s", PillFooter(PillFooterOptions{}).PluginID())
	}
}

func TestPillFooterReportCommand(t *testing.T) {
	options := PillFooter(PillFooterOptions{ReportCommand: "tuios agent-statusline claude-code"}).ResolveOptions(styles.Theme{})
	if options["reportCommand"] != "tuios agent-statusline claude-code" {
		t.Errorf("expected report command option, got %v", options["reportCommand"])
	}
}

func TestMergeSettingsRemovesStatusLine(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	if err := os.MkdirAll(filepath.Join(home, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".claude", "settings.json"), []byte(`{"statusLine":{"command":"old"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	opts := testOptions()
	opts.RemoveStatusLine = true
	a := New(opts)

	resultPath, err := a.mergeSettings(t.TempDir(), styles.Theme{}, app.AgentContext{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	data, err := os.ReadFile(resultPath)
	if err != nil {
		t.Fatal(err)
	}
	var settings map[string]any
	if err := json.Unmarshal(data, &settings); err != nil {
		t.Fatal(err)
	}
	if v, ok := settings["statusLine"]; ok {
		t.Errorf("expected statusLine removed, got %v", v)
	}
}

func TestMergeSettingsWritesSkillOverrides(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	if err := os.MkdirAll(filepath.Join(home, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".claude", "settings.json"), []byte(`{"skillOverrides":{"mine":"on"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	opts := testOptions()
	opts.SkillOverrides = map[string]string{"anthropic-skills:docx": "off"}
	a := New(opts)

	resultPath, err := a.mergeSettings(t.TempDir(), styles.Theme{}, app.AgentContext{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	data, err := os.ReadFile(resultPath)
	if err != nil {
		t.Fatal(err)
	}
	var settings map[string]any
	if err := json.Unmarshal(data, &settings); err != nil {
		t.Fatal(err)
	}
	overrides, _ := settings["skillOverrides"].(map[string]any)
	if overrides["anthropic-skills:docx"] != "off" || overrides["mine"] != "on" {
		t.Errorf("expected merged skill overrides, got %v", overrides)
	}
}

func TestMergeSettingsWritesDefaultModeUnderPermissions(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	if err := os.MkdirAll(filepath.Join(home, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".claude", "settings.json"), []byte(`{"defaultMode":"auto"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	opts := testOptions()
	opts.DefaultMode = "auto"
	a := New(opts)

	resultPath, err := a.mergeSettings(t.TempDir(), styles.Theme{}, app.AgentContext{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	data, err := os.ReadFile(resultPath)
	if err != nil {
		t.Fatal(err)
	}
	var settings map[string]any
	if err := json.Unmarshal(data, &settings); err != nil {
		t.Fatal(err)
	}
	if v, ok := settings["defaultMode"]; ok {
		t.Errorf("expected top-level defaultMode removed, got %v", v)
	}
	permissions, _ := settings["permissions"].(map[string]any)
	if permissions["defaultMode"] != "auto" {
		t.Errorf("expected permissions.defaultMode auto, got %v", permissions["defaultMode"])
	}
}

func TestMergeSettingsDisablesDefaultOffPlugins(t *testing.T) {
	fakeHome := t.TempDir()
	t.Setenv("HOME", fakeHome)
	existing := map[string]any{
		"enabledPlugins": map[string]any{
			"gopls-lsp@claude-plugins-official": true,
			"unmanaged@m":                       true,
		},
	}
	if err := util.WriteJSONMap(filepath.Join(fakeHome, ".claude", "settings.json"), existing); err != nil {
		t.Fatalf("seed settings: %v", err)
	}

	opts := testOptions()
	opts.DefaultOffPlugins = []string{"bubbletea-tui@test-marketplace"}
	ctx := app.AgentContext{
		AgentConfigs: []app.AgentConfig{
			{DefaultOffPlugins: []string{"gopls-lsp@claude-plugins-official", "needed@m"}},
			{Plugins: []string{"needed@m"}},
		},
	}

	resultPath, err := New(opts).mergeSettings(t.TempDir(), styles.Theme{}, ctx)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	settings, err := util.ReadJSONMap(resultPath)
	if err != nil {
		t.Fatalf("read output: %v", err)
	}
	plugins, _ := settings["enabledPlugins"].(map[string]any)

	want := map[string]any{
		"gopls-lsp@claude-plugins-official": false,
		"bubbletea-tui@test-marketplace":    false,
		"needed@m":                          true,
		"always-on@test-marketplace":        true,
		"unmanaged@m":                       true,
	}
	for id, v := range want {
		if plugins[id] != v {
			t.Errorf("enabledPlugins[%q] = %v, want %v", id, plugins[id], v)
		}
	}
}

func TestMergeSettingsClaudeAiConnectors(t *testing.T) {
	cases := map[string]struct {
		disable  bool
		existing map[string]any
		want     any
	}{
		"disabled":          {disable: true, want: true},
		"enabled removes":   {disable: false, existing: map[string]any{"disableClaudeAiConnectors": true}, want: nil},
		"enabled untouched": {disable: false, want: nil},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			fakeHome := t.TempDir()
			t.Setenv("HOME", fakeHome)
			if tc.existing != nil {
				if err := util.WriteJSONMap(filepath.Join(fakeHome, ".claude", "settings.json"), tc.existing); err != nil {
					t.Fatalf("seed settings: %v", err)
				}
			}
			opts := testOptions()
			opts.DisableClaudeAiConnectors = tc.disable
			resultPath, err := New(opts).mergeSettings(t.TempDir(), styles.Theme{}, app.AgentContext{})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			settings, err := util.ReadJSONMap(resultPath)
			if err != nil {
				t.Fatalf("read output: %v", err)
			}
			if got := settings["disableClaudeAiConnectors"]; got != tc.want {
				t.Errorf("disableClaudeAiConnectors = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestEnvSourcesSecretsFile(t *testing.T) {
	setup, err := New(Options{}).Env(app.AgentContext{})
	if err != nil {
		t.Fatal(err)
	}
	want := `if [ -f "$HOME/.config/shizuku/secrets.env" ]; then set -a; . "$HOME/.config/shizuku/secrets.env"; set +a; fi`
	if !slices.Contains(setup.ZshenvScripts, want) {
		t.Errorf("ZshenvScripts = %v, want to contain %q", setup.ZshenvScripts, want)
	}
	if slices.Contains(setup.PreInitScripts, want) {
		t.Errorf("PreInitScripts = %v, want secrets line only in ZshenvScripts", setup.PreInitScripts)
	}
	if len(setup.InitScripts) != 0 {
		t.Errorf("InitScripts = %v, want none without agent configs", setup.InitScripts)
	}
}

func TestEnvEmitsAgentShellInitScripts(t *testing.T) {
	agents := app.AgentContext{AgentConfigs: []app.AgentConfig{
		{ShellInitScripts: []string{`eval "$(a init)"`}},
		{ShellInitScripts: []string{`eval "$(b init)"`, `eval "$(a init)"`}},
	}}
	setup, err := New(Options{}).Env(agents)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{`eval "$(a init)"`, `eval "$(b init)"`}
	if !slices.Equal(setup.InitScripts, want) {
		t.Errorf("InitScripts = %v, want %v", setup.InitScripts, want)
	}
}

func TestMergeSettingsRemoteLeavesSandboxAndConnectors(t *testing.T) {
	fakeHome := t.TempDir()
	t.Setenv("HOME", fakeHome)
	existing := map[string]any{
		"sandbox":                   map[string]any{"enabled": false},
		"disableClaudeAiConnectors": true,
	}
	if err := util.WriteJSONMap(filepath.Join(fakeHome, ".claude", "settings.json"), existing); err != nil {
		t.Fatalf("seed settings: %v", err)
	}

	opts := testOptions()
	opts.Remote = true
	ctx := app.AgentContext{AgentConfigs: []app.AgentConfig{
		{SandboxAllowedDomains: []string{"example.com"}},
		{Plugins: []string{"go@go-skills"}},
	}}
	resultPath, err := New(opts).mergeSettings(t.TempDir(), styles.Theme{}, ctx)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	settings, err := util.ReadJSONMap(resultPath)
	if err != nil {
		t.Fatalf("read output: %v", err)
	}

	if sandbox, _ := settings["sandbox"].(map[string]any); len(sandbox) != 1 || sandbox["enabled"] != false {
		t.Errorf("sandbox = %v, want existing value untouched", settings["sandbox"])
	}
	if settings["disableClaudeAiConnectors"] != true {
		t.Errorf("disableClaudeAiConnectors = %v, want existing value untouched", settings["disableClaudeAiConnectors"])
	}
	plugins, _ := settings["enabledPlugins"].(map[string]any)
	if plugins["go@go-skills"] != true || plugins["always-on@test-marketplace"] != true {
		t.Errorf("enabledPlugins = %v", plugins)
	}
	known, _ := settings["extraKnownMarketplaces"].(map[string]any)
	if _, ok := known["test-marketplace"]; !ok {
		t.Errorf("extraKnownMarketplaces = %v, want test-marketplace", known)
	}
}

func TestMergeSettingsRemoteAddsNoSandbox(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	opts := testOptions()
	opts.Remote = true
	resultPath, err := New(opts).mergeSettings(t.TempDir(), styles.Theme{}, app.AgentContext{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	settings, err := util.ReadJSONMap(resultPath)
	if err != nil {
		t.Fatalf("read output: %v", err)
	}
	if _, ok := settings["sandbox"]; ok {
		t.Errorf("sandbox = %v, want unset", settings["sandbox"])
	}
}

func TestGenerateWritesClaudeMD(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	content := "- use `code` and <placeholders> verbatim\n"
	opts := testOptions()
	opts.ClaudeMD = content
	ctx := &app.Context{OutDir: t.TempDir()}

	result, err := New(opts).Generate(ctx, app.AgentContext{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	data, err := os.ReadFile(result.FileMap["CLAUDE.md"])
	if err != nil {
		t.Fatalf("read CLAUDE.md: %v", err)
	}
	if string(data) != content {
		t.Errorf("CLAUDE.md = %q, want %q", data, content)
	}
}

func TestGenerateWithoutClaudeMDLeavesItUnmanaged(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	result, err := New(testOptions()).Generate(&app.Context{OutDir: t.TempDir()}, app.AgentContext{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, ok := result.FileMap["CLAUDE.md"]; ok {
		t.Error("expected CLAUDE.md to be unmanaged without ClaudeMD")
	}
}

func TestRemoteSyncLeavesGlobalConfigAlone(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	globalPath := filepath.Join(home, ".claude.json")
	seed := `{"mcpServers":{"keep":{}}}`
	if err := os.WriteFile(globalPath, []byte(seed), 0o600); err != nil {
		t.Fatal(err)
	}

	opts := testOptions()
	opts.Remote = true
	opts.GlobalConfig = map[string]any{"leftArrowOpensAgents": false}
	opts.UserMcpServers = map[string]map[string]any{"zoo": {"type": "stdio"}}
	agents := app.AgentContext{AgentConfigs: []app.AgentConfig{
		{UserMcpServers: map[string]map[string]any{"homeassistant": {"type": "http"}}},
	}}
	if err := New(opts).Sync(&app.Context{OutDir: t.TempDir()}, agents); err != nil {
		t.Fatalf("Sync: %v", err)
	}

	data, err := os.ReadFile(globalPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != seed {
		t.Errorf("~/.claude.json = %s, want unchanged", data)
	}
	if _, err := os.Stat(filepath.Join(home, ".claude", "settings.json")); err != nil {
		t.Errorf("expected settings.json to be synced: %v", err)
	}
}

func TestMergeSettingsRewritesADeclaredMarketplaceSourceAndKeepsItsOtherKeys(t *testing.T) {
	fakeHome := t.TempDir()
	t.Setenv("HOME", fakeHome)
	if err := os.MkdirAll(filepath.Join(fakeHome, ".claude"), 0o755); err != nil {
		t.Fatalf("failed to create fake .claude dir: %v", err)
	}
	existing := []byte(`{"extraKnownMarketplaces":{"pinned":{"source":{"source":"github","repo":"example/pinned"},"autoUpdate":true},"hand-added":{"source":{"source":"github","repo":"example/hand-added"}}}}`)
	if err := os.WriteFile(filepath.Join(fakeHome, ".claude", "settings.json"), existing, 0o644); err != nil {
		t.Fatalf("failed to write fake settings.json: %v", err)
	}

	opts := testOptions()
	opts.Marketplaces = map[string]app.Marketplace{"pinned": {Repo: "example/pinned", Ref: "next"}}
	result, err := New(opts).mergeSettings(t.TempDir(), styles.Theme{}, app.AgentContext{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	data, err := os.ReadFile(result)
	if err != nil {
		t.Fatalf("failed to read output: %v", err)
	}
	var settings map[string]any
	if err := json.Unmarshal(data, &settings); err != nil {
		t.Fatalf("failed to parse output: %v", err)
	}

	marketplaces := settings["extraKnownMarketplaces"].(map[string]any)
	pinned := marketplaces["pinned"].(map[string]any)
	want := map[string]any{"source": "github", "repo": "example/pinned", "ref": "next"}
	if !reflect.DeepEqual(pinned["source"], want) {
		t.Errorf("pinned source = %v, want %v", pinned["source"], want)
	}
	if pinned["autoUpdate"] != true {
		t.Errorf("expected autoUpdate to be kept, got %v", pinned["autoUpdate"])
	}
	if _, ok := marketplaces["hand-added"]; !ok {
		t.Error("expected an undeclared marketplace to be kept")
	}
}

func TestAutoCompactOptionsFillEnvAndGlobalConfig(t *testing.T) {
	enabled := false
	a := New(Options{
		Env:                map[string]string{"A": "1"},
		GlobalConfig:       map[string]any{"b": true},
		AutoCompactEnabled: &enabled,
		AutoCompactPercent: 90,
	})

	env := a.env()
	if env["CLAUDE_AUTOCOMPACT_PCT_OVERRIDE"] != "90" || env["A"] != "1" {
		t.Errorf("unexpected env %v", env)
	}
	cfg := a.globalConfig()
	if cfg["autoCompactEnabled"] != false || cfg["b"] != true {
		t.Errorf("unexpected global config %v", cfg)
	}
}

func TestAutoCompactOptionsUnsetAddNothing(t *testing.T) {
	a := New(Options{})

	if len(a.env()) != 0 || len(a.globalConfig()) != 0 {
		t.Errorf("expected nothing, got %v %v", a.env(), a.globalConfig())
	}
}

func TestMergeSettingsWritesAutoModeWithDefaults(t *testing.T) {
	fakeHome := t.TempDir()
	t.Setenv("HOME", fakeHome)
	existing := map[string]any{
		"autoMode": map[string]any{
			"environment": []any{"keep me"},
			"hard_deny":   []any{"untouched"},
		},
	}
	if err := util.WriteJSONMap(filepath.Join(fakeHome, ".claude", "settings.json"), existing); err != nil {
		t.Fatalf("seed settings: %v", err)
	}

	opts := testOptions()
	opts.AutoMode = AutoModeOptions{
		Environment: []string{"env rule"},
		Allow:       []string{"allow rule"},
		SoftDeny:    []string{"deny rule"},
	}
	run := func() map[string]any {
		path, err := New(opts).mergeSettings(t.TempDir(), styles.Theme{}, app.AgentContext{})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		settings, err := util.ReadJSONMap(path)
		if err != nil {
			t.Fatalf("read output: %v", err)
		}
		autoMode, _ := settings["autoMode"].(map[string]any)
		return autoMode
	}
	autoMode := run()
	want := map[string][]any{
		"environment": {"$defaults", "keep me", "env rule"},
		"allow":       {"$defaults", "allow rule"},
		"soft_deny":   {"$defaults", "deny rule"},
		"hard_deny":   {"untouched"},
	}
	for key, w := range want {
		if got, _ := autoMode[key].([]any); !reflect.DeepEqual(got, w) {
			t.Errorf("autoMode[%q] = %v, want %v", key, got, w)
		}
	}
	if again := run(); !reflect.DeepEqual(again, autoMode) {
		t.Errorf("second merge changed autoMode: %v vs %v", again, autoMode)
	}
}

func TestMergeSettingsOmitsAutoModeWhenUnset(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	path, err := New(testOptions()).mergeSettings(t.TempDir(), styles.Theme{}, app.AgentContext{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	settings, _ := util.ReadJSONMap(path)
	if _, ok := settings["autoMode"]; ok {
		t.Error("expected no autoMode block")
	}
}
