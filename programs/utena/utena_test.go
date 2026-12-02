package utena

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eleonorayaya/shizuku/app"
	"github.com/eleonorayaya/shizuku/styles"
	"github.com/eleonorayaya/shizuku/styles/themes"
)

const oldHookCommand = `utena hook post-checkout "$@" >/dev/null 2>&1 || :`

func gitConfigGetAll(t *testing.T, key string) []string {
	t.Helper()
	out, err := exec.Command("git", "config", "--global", "--get-all", key).Output()
	if err != nil {
		return nil
	}
	return strings.Split(strings.TrimSpace(string(out)), "\n")
}

func setOldGitHook(t *testing.T) {
	t.Helper()
	for _, kv := range [][2]string{{"hook.utena.command", oldHookCommand}, {"hook.utena.event", "post-checkout"}} {
		if out, err := exec.Command("git", "config", "--global", "--add", kv[0], kv[1]).CombinedOutput(); err != nil {
			t.Fatalf("git config %s: %v: %s", kv[0], err, out)
		}
	}
}

func TestRemoveGitHook_ClearsTheOldHook(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(t.TempDir(), "gitconfig"))
	setOldGitHook(t)

	if err := removeGitHook(); err != nil {
		t.Fatalf("removeGitHook: %v", err)
	}

	for _, key := range []string{"hook.utena.command", "hook.utena.event"} {
		if got := gitConfigGetAll(t, key); got != nil {
			t.Errorf("%s = %v, want unset", key, got)
		}
	}
}

func TestRemoveGitHook_SucceedsWhenNothingIsSet(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(t.TempDir(), "gitconfig"))

	for range 2 {
		if err := removeGitHook(); err != nil {
			t.Fatalf("removeGitHook: %v", err)
		}
	}
}

func TestDropCloneOnOtherBranch(t *testing.T) {
	cases := map[string]struct {
		branch   string
		wantKept bool
	}{
		"on next": {branch: "next", wantKept: true},
		"on main": {branch: "main", wantKept: false},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			repo := filepath.Join(t.TempDir(), "utena")
			if out, err := exec.Command("git", "init", "-q", "-b", tc.branch, repo).CombinedOutput(); err != nil {
				t.Fatalf("git init: %v: %s", err, out)
			}

			if err := dropCloneOnOtherBranch(repo); err != nil {
				t.Fatalf("dropCloneOnOtherBranch: %v", err)
			}

			_, err := os.Stat(repo)
			if kept := err == nil; kept != tc.wantKept {
				t.Errorf("clone kept = %v, want %v", kept, tc.wantKept)
			}
		})
	}
}

func TestDropCloneOnOtherBranch_NoClone(t *testing.T) {
	if err := dropCloneOnOtherBranch(filepath.Join(t.TempDir(), "missing")); err != nil {
		t.Fatalf("dropCloneOnOtherBranch: %v", err)
	}
}

func TestEnvLoadsCompletionAfterCompinit(t *testing.T) {
	env, err := New(Options{}).Env()
	if err != nil {
		t.Fatalf("Env: %v", err)
	}
	if len(env.PostInitScripts) != 1 || !strings.Contains(env.PostInitScripts[0], "utena completion zsh") {
		t.Errorf("PostInitScripts = %v", env.PostInitScripts)
	}
	if len(env.InitScripts) != 0 {
		t.Errorf("InitScripts = %v, want none: completion must load after compinit", env.InitScripts)
	}
}

func TestGenerate_ThemeHasNoEmptyColors(t *testing.T) {
	ctx := &app.Context{
		OutDir: t.TempDir(),
		Styles: styles.New(styles.WithTheme(themes.MonadeDark)),
	}

	result, err := New(Options{}).Generate(ctx)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}

	raw, err := os.ReadFile(result.FileMap["theme.json"])
	if err != nil {
		t.Fatalf("read theme.json: %v", err)
	}

	var theme map[string]string
	if err := json.Unmarshal(raw, &theme); err != nil {
		t.Fatalf("parse theme.json: %v", err)
	}

	for key, value := range theme {
		if value == "" {
			t.Errorf("theme.json key %q is empty", key)
		}
	}
}

func TestGenerate_DaemonBrowser(t *testing.T) {
	cases := map[string]struct {
		app  *App
		want string
	}{
		"default": {app: New(Options{}), want: ""},
		"firefox": {app: New(Options{Browser: "firefox"}), want: "firefox"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			ctx := &app.Context{
				OutDir: t.TempDir(),
				Styles: styles.New(styles.WithTheme(themes.MonadeDark)),
			}
			result, err := tc.app.Generate(ctx)
			if err != nil {
				t.Fatalf("Generate: %v", err)
			}
			raw, err := os.ReadFile(result.FileMap["daemon.json"])
			if err != nil {
				t.Fatalf("read daemon.json: %v", err)
			}
			var daemon struct {
				Browser string `json:"browser"`
			}
			if err := json.Unmarshal(raw, &daemon); err != nil {
				t.Fatalf("parse daemon.json: %v", err)
			}
			if daemon.Browser != tc.want {
				t.Errorf("browser = %q, want %q", daemon.Browser, tc.want)
			}
		})
	}
}

func TestGenerate_DaemonBundles(t *testing.T) {
	cases := map[string]struct {
		opts Options
		want string
	}{
		"none":    {opts: Options{}, want: `{}`},
		"browser": {opts: Options{Browser: "firefox"}, want: `{"browser":"firefox"}`},
		"bundles": {
			opts: Options{Browser: "firefox", Bundles: map[string]app.Bundle{
				"go":   {Plugins: []string{"gopls-lsp@claude-plugins-official", "go@go-skills"}},
				"docs": {Plugins: []string{"notion-workspace-plugin@notion-plugin-marketplace"}},
			}},
			want: `{"browser":"firefox","bundles":{` +
				`"docs":{"plugins":["notion-workspace-plugin@notion-plugin-marketplace"]},` +
				`"go":{"plugins":["gopls-lsp@claude-plugins-official","go@go-skills"]}}}`,
		},
		"mcp servers": {
			opts: Options{
				Bundles: map[string]app.Bundle{
					"homelab": {McpServers: []string{"homeassistant"}},
					"mixed":   {Plugins: []string{"p@m"}, McpServers: []string{"zoo"}},
					"empty":   {},
				},
				McpServers: map[string]map[string]any{
					"homeassistant": {"type": "http", "url": "https://example.test/mcp"},
					"zoo":           {"type": "stdio", "command": "uvx", "args": []any{"zoo-mcp"}},
				},
			},
			want: `{"bundles":{` +
				`"empty":{},` +
				`"homelab":{"mcp_servers":["homeassistant"]},` +
				`"mixed":{"mcp_servers":["zoo"],"plugins":["p@m"]}},` +
				`"mcp_servers":{` +
				`"homeassistant":{"type":"http","url":"https://example.test/mcp"},` +
				`"zoo":{"args":["zoo-mcp"],"command":"uvx","type":"stdio"}}}`,
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			ctx := &app.Context{
				OutDir: t.TempDir(),
				Styles: styles.New(styles.WithTheme(themes.MonadeDark)),
			}
			result, err := New(tc.opts).Generate(ctx)
			if err != nil {
				t.Fatalf("Generate: %v", err)
			}
			raw, err := os.ReadFile(result.FileMap["daemon.json"])
			if err != nil {
				t.Fatalf("read daemon.json: %v", err)
			}
			var got, want any
			if err := json.Unmarshal(raw, &got); err != nil {
				t.Fatalf("parse daemon.json: %v\n%s", err, raw)
			}
			if err := json.Unmarshal([]byte(tc.want), &want); err != nil {
				t.Fatal(err)
			}
			gotJSON, _ := json.Marshal(got)
			wantJSON, _ := json.Marshal(want)
			if string(gotJSON) != string(wantJSON) {
				t.Errorf("daemon.json = %s, want %s", gotJSON, wantJSON)
			}
		})
	}
}

func TestAgentConfigHasNoShellInit(t *testing.T) {
	if got := New(Options{}).AgentConfig().ShellInitScripts; len(got) != 0 {
		t.Errorf("ShellInitScripts = %v, want none: utena has no shell-init command", got)
	}
}

func TestFollowerInstallSkipsCloneAndBuild(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("PATH", t.TempDir())

	if err := New(Options{Follower: true}).Install(&app.Context{}); err != nil {
		t.Fatalf("Install: %v", err)
	}
	if _, err := os.Stat(filepath.Join(os.Getenv("HOME"), cloneDir)); !os.IsNotExist(err) {
		t.Errorf("expected no clone, got err %v", err)
	}
}

func TestFollowerSyncWritesDaemonConfigAndRemovesGitHook(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(home, "gitconfig"))
	setOldGitHook(t)

	ctx := &app.Context{
		OutDir: t.TempDir(),
		Styles: styles.New(styles.WithTheme(themes.MonadeDark)),
	}
	opts := Options{
		Follower: true,
		Bundles:  map[string]app.Bundle{"go": {Plugins: []string{"go@go-skills"}}},
	}
	if err := New(opts).Sync(ctx); err != nil {
		t.Fatalf("Sync: %v", err)
	}

	raw, err := os.ReadFile(filepath.Join(home, ".config", "utena", "daemon.json"))
	if err != nil {
		t.Fatalf("read daemon.json: %v", err)
	}
	if want := `"go@go-skills"`; !strings.Contains(string(raw), want) {
		t.Errorf("daemon.json missing %s: %s", want, raw)
	}
	if strings.Contains(string(raw), "follower") {
		t.Errorf("daemon.json should not carry the follower option: %s", raw)
	}
	if got := gitConfigGetAll(t, "hook.utena.command"); got != nil {
		t.Errorf("hook.utena.command = %v, want unset", got)
	}
}
