package crush

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/eleonorayaya/shizuku/app"
	"github.com/eleonorayaya/shizuku/styles"
	"github.com/eleonorayaya/shizuku/styles/themes"
)

var _ app.Agent = (*App)(nil)

func readConfig(t *testing.T, result *app.GenerateResult) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(result.FileMap["crush.json"])
	if err != nil {
		t.Fatal(err)
	}
	var config map[string]any
	if err := json.Unmarshal(raw, &config); err != nil {
		t.Fatal(err)
	}
	return config
}

func TestNameIsCrush(t *testing.T) {
	if New(Options{}).Name() != "crush" {
		t.Error("expected the app to be named crush")
	}
}

func TestGenerateWritesPermissionsHooksAndMcpWithoutTheme(t *testing.T) {
	opts := sampleOptions()
	opts.Policy.UserMcpServers = map[string]map[string]any{"zoo": {"type": "stdio", "command": "uvx"}}

	result, err := New(opts).Generate(&app.Context{OutDir: t.TempDir()}, sampleAgents())
	if err != nil {
		t.Fatal(err)
	}
	config := readConfig(t, result)

	perms, _ := config["permissions"].(map[string]any)
	if safe, _ := perms["safe_commands"].([]any); len(safe) != 2 || safe[0] != "task build" {
		t.Errorf("unexpected safe_commands: %v", perms)
	}
	hooks, _ := config["hooks"].(map[string]any)
	pre, _ := hooks["PreToolUse"].([]any)
	if len(pre) != 1 {
		t.Fatalf("expected one PreToolUse hook, got %v", hooks)
	}
	entry, _ := pre[0].(map[string]any)
	if entry["matcher"] != "^(edit|write|multiedit|bash)$" || !strings.HasSuffix(entry["command"].(string), "/.config/crush/hooks/crush-permissions.sh") {
		t.Errorf("unexpected hook entry: %v", entry)
	}
	if mcp, _ := config["mcp"].(map[string]any); mcp["zoo"] == nil {
		t.Errorf("expected the zoo server in mcp: %v", config["mcp"])
	}
	if _, ok := config["options"]; ok {
		t.Error("options must only be written with a theme")
	}
	if _, ok := result.FileMap["hooks/crush-permissions.sh"]; !ok {
		t.Error("expected the hook script in the file map")
	}
}

func TestGenerateWritesThemeOptionsWithTheme(t *testing.T) {
	ctx := &app.Context{OutDir: t.TempDir(), Styles: styles.New(styles.WithTheme(themes.Sylveon))}
	result, err := New(sampleOptions()).Generate(ctx, sampleAgents())
	if err != nil {
		t.Fatal(err)
	}
	config := readConfig(t, result)
	for _, key := range []string{"permissions", "hooks", "options"} {
		if _, ok := config[key]; !ok {
			t.Errorf("expected %s in crush.json", key)
		}
	}
	if _, ok := result.FileMap["themes/shizuku.json"]; !ok {
		t.Error("expected the theme file in the file map")
	}
}

func TestGenerateOmitsMcpWhenThereAreNoServers(t *testing.T) {
	result, err := New(sampleOptions()).Generate(&app.Context{OutDir: t.TempDir()}, sampleAgents())
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := readConfig(t, result)["mcp"]; ok {
		t.Error("expected no mcp key without servers")
	}
}

func TestGenerateFailsOnInvalidDenyEntry(t *testing.T) {
	opts := sampleOptions()
	opts.Policy.DeniedBashCommands = []string{"aws;ls"}
	if _, err := New(opts).Generate(&app.Context{OutDir: t.TempDir()}, sampleAgents()); err == nil {
		t.Error("expected Generate to fail closed on an invalid deny entry")
	}
}

func TestGenerateSurvivesInvalidAllowEntry(t *testing.T) {
	captureWarnings(t)
	opts := sampleOptions()
	opts.ExtraAllowed = append(opts.ExtraAllowed, "gh api repos/*/pulls:*")
	if _, err := New(opts).Generate(&app.Context{OutDir: t.TempDir()}, sampleAgents()); err != nil {
		t.Errorf("an invalid allow entry must not fail Generate: %v", err)
	}
}
