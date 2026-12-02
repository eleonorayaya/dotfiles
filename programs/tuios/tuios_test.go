package tuios

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eleonorayaya/shizuku/app"
	"github.com/eleonorayaya/shizuku/styles"
	"github.com/eleonorayaya/shizuku/styles/themes"
)

func isolateConfigDir(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	configDir, err := os.UserConfigDir()
	if err != nil {
		t.Fatalf("failed to resolve user config dir: %v", err)
	}
	dir := filepath.Join(configDir, "tuios")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("failed to create config dir: %v", err)
	}
	return dir
}

func TestGenerateConfigUsesThemeColors(t *testing.T) {
	isolateConfigDir(t)
	ctx := &app.Context{
		OutDir: t.TempDir(),
		Styles: styles.New(styles.WithTheme(themes.Sylveon)),
	}

	result, err := New(Options{}).Generate(ctx)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	data, err := os.ReadFile(result.FileMap["config.toml"])
	if err != nil {
		t.Fatalf("failed to read config: %v", err)
	}
	config := string(data)

	c := ctx.Styles.Theme.Colors
	for _, want := range []string{
		`border_focused_color = "` + c.Primary + `"`,
		`bg = "` + c.Selection + `"`,
		`cursor_bg = "` + c.Cursor + `"`,
	} {
		if !strings.Contains(config, want) {
			t.Errorf("expected config to contain %s", want)
		}
	}
	if strings.Contains(config, "&#") || strings.Contains(config, "&quot;") {
		t.Error("expected config to be free of HTML escapes")
	}
}

func generateConfig(t *testing.T, opts Options) string {
	t.Helper()
	isolateConfigDir(t)
	return generateConfigInPlace(t, opts)
}

func generateConfigInPlace(t *testing.T, opts Options) string {
	t.Helper()
	ctx := &app.Context{
		OutDir: t.TempDir(),
		Styles: styles.New(styles.WithTheme(themes.Sylveon)),
	}

	result, err := New(opts).Generate(ctx)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	data, err := os.ReadFile(result.FileMap["config.toml"])
	if err != nil {
		t.Fatalf("failed to read config: %v", err)
	}
	return string(data)
}

func TestGenerateConfigHasNoOldUtenaBindings(t *testing.T) {
	for _, opts := range []Options{{}, {Remote: true}} {
		config := generateConfig(t, opts)

		for _, unwanted := range []string{"prefix+p", "utena", "UTENA_POPUP", "[hooks]", "localhost:3333", "&#", "&quot;"} {
			if strings.Contains(config, unwanted) {
				t.Errorf("expected config (remote=%v) to not contain %s, got:\n%s", opts.Remote, unwanted, config)
			}
		}
		if !strings.Contains(config, "[daemon]\nresume_agents = \"auto\"\n") {
			t.Errorf("expected config (remote=%v) to keep resume_agents = \"auto\"", opts.Remote)
		}
		if !strings.HasSuffix(config, "right = [\"notifications\", \"clock\"]\n") {
			t.Errorf("unexpected config tail %q", config[len(config)-80:])
		}
	}
}

func TestGenerateConfigPrefersZsh(t *testing.T) {
	for _, opts := range []Options{{}, {Remote: true}} {
		if config := generateConfig(t, opts); !strings.HasPrefix(config, "[appearance]\npreferred_shell = '/bin/zsh'\nhide_window_buttons = true\n") {
			t.Errorf("expected config to prefer zsh (remote=%v), got:\n%s", opts.Remote, config[:120])
		}
	}
}

func TestRemoteInstallIsNoop(t *testing.T) {
	if err := New(Options{Remote: true}).Install(&app.Context{}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func writeExistingConfig(t *testing.T, contents string) {
	t.Helper()
	dir := isolateConfigDir(t)
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte(contents), 0o644); err != nil {
		t.Fatalf("failed to write existing config: %v", err)
	}
}

func TestGenerateConfigKeepsExistingHosts(t *testing.T) {
	writeExistingConfig(t, `[appearance]
theme = "stale"

[hosts.build]
address = "build.example"
ssh_options = ["-A"]

[hosts."*"]
connect_timeout = "10s"
`)

	config := generateConfigInPlace(t, Options{})

	for _, want := range []string{
		"[hosts.build]\naddress = \"build.example\"\nssh_options = [\"-A\"]\n",
		"[hosts.\"*\"]\nconnect_timeout = \"10s\"\n",
		"right = [\"notifications\", \"clock\"]\n\n[hosts]\n",
	} {
		if !strings.Contains(config, want) {
			t.Errorf("expected config to contain %q, got:\n%s", want, config)
		}
	}
	if strings.Contains(config, `theme = "stale"`) {
		t.Error("expected only the hosts table to be kept")
	}
}

func TestGenerateConfigWithoutExistingHostsAddsNone(t *testing.T) {
	writeExistingConfig(t, "[appearance]\ntheme = \"stale\"\n")

	if config := generateConfigInPlace(t, Options{}); strings.Contains(config, "[hosts") {
		t.Errorf("expected no hosts table, got:\n%s", config)
	}
}

func TestGenerateConfigRejectsUnparsableExistingConfig(t *testing.T) {
	writeExistingConfig(t, "[hosts\n")

	ctx := &app.Context{OutDir: t.TempDir(), Styles: styles.New(styles.WithTheme(themes.Sylveon))}
	if _, err := New(Options{}).Generate(ctx); err == nil {
		t.Error("expected an unparsable config to stop the sync rather than drop its hosts")
	}
}
