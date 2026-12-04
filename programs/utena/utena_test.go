package utena

import (
	"encoding/json"
	"encoding/xml"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eleonorayaya/shizuku/app"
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

func TestRemoveOrphans(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := filepath.Join(home, ".config", "utena")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"daemon.json", "theme.json", "config.json"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("{}"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	for range 2 {
		if err := removeOrphans(); err != nil {
			t.Fatalf("removeOrphans: %v", err)
		}
	}

	for _, name := range []string{"daemon.json", "theme.json"} {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Errorf("%s: expected removed, got err %v", name, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "config.json")); err != nil {
		t.Errorf("config.json should be kept: %v", err)
	}
}

func TestRemoveOrphans_FreshMachine(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	if err := removeOrphans(); err != nil {
		t.Fatalf("removeOrphans: %v", err)
	}
}

func TestSyncRemovesOrphansAndGitHook(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(home, "gitconfig"))
	setOldGitHook(t)
	dir := filepath.Join(home, ".config", "utena")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "daemon.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := New(Options{}).Sync(&app.Context{OutDir: t.TempDir()}); err != nil {
		t.Fatalf("Sync: %v", err)
	}

	if _, err := os.Stat(filepath.Join(dir, "daemon.json")); !os.IsNotExist(err) {
		t.Errorf("expected daemon.json removed, got err %v", err)
	}
	if got := gitConfigGetAll(t, "hook.utena.command"); got != nil {
		t.Errorf("hook.utena.command = %v, want unset", got)
	}
}

func generate(t *testing.T, opts Options) *app.GenerateResult {
	t.Helper()
	result, err := New(opts).Generate(&app.Context{OutDir: t.TempDir()})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	return result
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func liveConfig(home string) string {
	return filepath.Join(home, "Library", "Application Support", "utena", "config.json")
}

func plistPath(home string) string {
	return filepath.Join(home, "Library", "LaunchAgents", serverLabel+".plist")
}

func markerFile(home string) string {
	return filepath.Join(home, ".config", "shizuku", "utena-server.loaded.plist")
}

func TestGenerateWithoutOptionsHasNoFiles(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	result := generate(t, Options{})

	if result.FileMap == nil || len(result.FileMap) != 0 {
		t.Errorf("FileMap = %v, want empty and non-nil", result.FileMap)
	}
	changed, err := app.DiffAppFiles(result)
	if err != nil || len(changed) != 0 {
		t.Errorf("DiffAppFiles = %v, %v", changed, err)
	}
}

func TestGeneratePlist(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	result := generate(t, Options{SQLite: "~/utena/record.db"})

	if result.DestDir != "~/Library/LaunchAgents/" {
		t.Errorf("DestDir = %q", result.DestDir)
	}
	if len(result.FileMap) != 1 {
		t.Fatalf("FileMap = %v, want only the plist", result.FileMap)
	}
	plist := readFile(t, result.FileMap[plistName])

	var parsed struct{}
	if err := xml.Unmarshal([]byte(plist), &parsed); err != nil {
		t.Fatalf("plist is not XML: %v", err)
	}
	logPath := filepath.Join(home, "Library", "Logs", "utena-server.log")
	for _, want := range []string{
		"<string>" + serverLabel + "</string>",
		"<string>" + filepath.Join(home, "go", "bin", "utena") + "</string>",
		"<string>server</string>",
		"<string>--sqlite</string>",
		"<string>" + filepath.Join(home, "utena", "record.db") + "</string>",
		"<string>" + logPath + "</string>",
		"<key>RunAtLoad</key>\n\t<true/>",
		"<key>KeepAlive</key>\n\t<true/>",
	} {
		if !strings.Contains(plist, want) {
			t.Errorf("plist lacks %q:\n%s", want, plist)
		}
	}
	if strings.Contains(plist, "~") {
		t.Errorf("plist has an unexpanded path:\n%s", plist)
	}
}

func syncClient(t *testing.T, url string) error {
	t.Helper()
	return New(Options{ServerURL: url}).syncClientConfig()
}

func TestSyncClientConfig(t *testing.T) {
	const existing = `{
  "client": {"host": "laptop", "timeout": "5s", "server": "http://old"},
  "server": {"listen": "127.0.0.1:9000"},
  "work": {"port": 1234}
}`
	cases := map[string]struct {
		existing string
		wantErr  bool
		want     map[string]any
	}{
		"no file": {
			want: map[string]any{"client": map[string]any{"server": "https://utena.example"}},
		},
		"keeps every other key": {
			existing: existing,
			want: map[string]any{
				"client": map[string]any{"host": "laptop", "timeout": "5s", "server": "https://utena.example"},
				"server": map[string]any{"listen": "127.0.0.1:9000"},
				"work":   map[string]any{"port": float64(1234)},
			},
		},
		"no client section": {
			existing: `{"work": {"port": 1}}`,
			want: map[string]any{
				"client": map[string]any{"server": "https://utena.example"},
				"work":   map[string]any{"port": float64(1)},
			},
		},
		"invalid json":        {existing: `{"client":`, wantErr: true},
		"client is not a map": {existing: `{"client": "x"}`, wantErr: true},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			if tc.existing != "" {
				writeFile(t, liveConfig(home), tc.existing)
			}

			err := syncClient(t, "https://utena.example")

			if tc.wantErr {
				if err == nil {
					t.Fatal("syncClientConfig succeeded")
				}
				if readFile(t, liveConfig(home)) != tc.existing {
					t.Error("the live config changed on an error")
				}
				return
			}
			if err != nil {
				t.Fatalf("syncClientConfig: %v", err)
			}
			var got map[string]any
			if err := json.Unmarshal([]byte(readFile(t, liveConfig(home))), &got); err != nil {
				t.Fatal(err)
			}
			gotJSON, _ := json.Marshal(got)
			wantJSON, _ := json.Marshal(tc.want)
			if string(gotJSON) != string(wantJSON) {
				t.Errorf("config = %s, want %s", gotJSON, wantJSON)
			}
		})
	}
}

func TestSyncClientConfigKeepsTheFileMode(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	writeFile(t, liveConfig(home), `{"client":{"host":"laptop"}}`)
	if err := os.Chmod(liveConfig(home), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := syncClient(t, "https://utena.example"); err != nil {
		t.Fatalf("syncClientConfig: %v", err)
	}

	info, err := os.Stat(liveConfig(home))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v, want 0600", info.Mode().Perm())
	}
	if _, err := os.Stat(liveConfig(home) + ".bak"); !os.IsNotExist(err) {
		t.Errorf("a .bak was made: %v", err)
	}
}

func TestSyncClientConfigLeavesAnUpToDateFileAlone(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	const compact = `{"client":{"server":"https://utena.example","host":"laptop"},"work":{"port":1}}`
	writeFile(t, liveConfig(home), compact)

	for range 2 {
		if err := syncClient(t, "https://utena.example"); err != nil {
			t.Fatalf("syncClientConfig: %v", err)
		}
	}

	if got := readFile(t, liveConfig(home)); got != compact {
		t.Errorf("config = %q, want it untouched", got)
	}
}

func TestSyncClientConfigWithoutAServerURLWritesNothing(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	if err := syncClient(t, ""); err != nil {
		t.Fatalf("syncClientConfig: %v", err)
	}

	if _, err := os.Stat(liveConfig(home)); !os.IsNotExist(err) {
		t.Errorf("config written without a server URL: %v", err)
	}
}

func TestSyncWritesFilesAndNeverCallsLaunchctl(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(home, "gitconfig"))
	fake := newFakeLaunchctl(t, false)
	a := New(Options{ServerURL: "http://127.0.0.1:8484", SQLite: "~/utena/record.db"})

	for range 2 {
		if err := a.Sync(&app.Context{OutDir: t.TempDir()}); err != nil {
			t.Fatalf("Sync: %v", err)
		}
	}

	if got := fake.calls(t); len(got) != 0 {
		t.Errorf("launchctl calls = %v, want none", got)
	}
	if !strings.Contains(readFile(t, plistPath(home)), "--sqlite") {
		t.Error("plist not written")
	}
	if !strings.Contains(readFile(t, liveConfig(home)), "http://127.0.0.1:8484") {
		t.Error("client config not written")
	}
	first := readFile(t, plistPath(home))
	if err := a.Sync(&app.Context{OutDir: t.TempDir()}); err != nil {
		t.Fatalf("Sync: %v", err)
	}
	if readFile(t, plistPath(home)) != first {
		t.Error("a second sync changed the plist")
	}
}

func TestSyncPersonalWritesOnlyTheClientConfig(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(home, "gitconfig"))

	if err := New(Options{ServerURL: "https://utena.example"}).Sync(&app.Context{OutDir: t.TempDir()}); err != nil {
		t.Fatalf("Sync: %v", err)
	}

	if _, err := os.Stat(plistPath(home)); !os.IsNotExist(err) {
		t.Errorf("plist written without SQLite: %v", err)
	}
	if !strings.Contains(readFile(t, liveConfig(home)), "https://utena.example") {
		t.Error("client config not written")
	}
}

type fakeLaunchctl struct {
	log, state, failBootstrap string
}

func newFakeLaunchctl(t *testing.T, loaded bool) *fakeLaunchctl {
	t.Helper()
	dir := t.TempDir()
	f := &fakeLaunchctl{
		log:           filepath.Join(dir, "calls"),
		state:         filepath.Join(dir, "state"),
		failBootstrap: filepath.Join(dir, "fail-bootstrap"),
	}
	initial := "0"
	if loaded {
		initial = "1"
	}
	writeFile(t, f.state, initial)
	writeFile(t, f.log, "")
	script := "#!/bin/sh\n" +
		"echo \"$@\" >> '" + f.log + "'\n" +
		"case \"$1\" in\n" +
		"print) read s < '" + f.state + "'; [ \"$s\" = 1 ] || exit 1 ;;\n" +
		"bootstrap) [ -e '" + f.failBootstrap + "' ] && exit 1; echo 1 > '" + f.state + "' ;;\n" +
		"bootout) echo 0 > '" + f.state + "' ;;\n" +
		"esac\n"
	bin := filepath.Join(dir, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "launchctl"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte("#!/bin/sh\nexit 5\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	if found, err := exec.LookPath("launchctl"); err != nil || filepath.Dir(found) != bin {
		t.Fatalf("launchctl resolves to %q (%v), want the fake in %s", found, err, bin)
	}
	return f
}

func (f *fakeLaunchctl) calls(t *testing.T) []string {
	t.Helper()
	var out []string
	for _, line := range strings.Split(readFile(t, f.log), "\n") {
		if line != "" && !strings.HasPrefix(line, "print ") {
			out = append(out, line)
		}
	}
	return out
}

func (f *fakeLaunchctl) setBootstrapFailing(t *testing.T, failing bool) {
	t.Helper()
	if failing {
		writeFile(t, f.failBootstrap, "")
		return
	}
	if err := os.Remove(f.failBootstrap); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
}

func TestStartServer(t *testing.T) {
	cases := map[string]struct {
		loaded    bool
		copy      string
		plist     string
		want      []string
		wantCopy  string
		noOptions bool
	}{
		"no sqlite option":        {plist: "v1", noOptions: true},
		"plist missing":           {},
		"not loaded":              {plist: "v1", want: []string{"bootstrap"}, wantCopy: "v1"},
		"not loaded, stale copy":  {plist: "v2", copy: "v1", want: []string{"bootstrap"}, wantCopy: "v2"},
		"loaded and unchanged":    {loaded: true, plist: "v1", copy: "v1", want: []string{"kickstart"}, wantCopy: "v1"},
		"loaded and changed":      {loaded: true, plist: "v2", copy: "v1", want: []string{"bootout", "bootstrap"}, wantCopy: "v2"},
		"loaded and copy missing": {loaded: true, plist: "v1", want: []string{"bootout", "bootstrap"}, wantCopy: "v1"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			fake := newFakeLaunchctl(t, tc.loaded)
			if tc.plist != "" {
				writeFile(t, plistPath(home), tc.plist)
			}
			if tc.copy != "" {
				writeFile(t, markerFile(home), tc.copy)
			}
			opts := Options{SQLite: "~/utena/record.db"}
			if tc.noOptions {
				opts = Options{}
			}

			if err := New(opts).startServer(); err != nil {
				t.Fatalf("startServer: %v", err)
			}

			var got []string
			for _, c := range fake.calls(t) {
				got = append(got, strings.Fields(c)[0])
			}
			if strings.Join(got, " ") != strings.Join(tc.want, " ") {
				t.Errorf("launchctl calls = %v, want %v", got, tc.want)
			}
			gotCopy := ""
			if data, err := os.ReadFile(markerFile(home)); err == nil {
				gotCopy = string(data)
			}
			if gotCopy != tc.wantCopy {
				t.Errorf("loaded copy = %q, want %q", gotCopy, tc.wantCopy)
			}
		})
	}
}

func TestStartServerCallArguments(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	fake := newFakeLaunchctl(t, true)
	writeFile(t, plistPath(home), "v1")
	writeFile(t, markerFile(home), "v1")
	a := New(Options{SQLite: "~/utena/record.db"})

	if err := a.startServer(); err != nil {
		t.Fatalf("startServer: %v", err)
	}
	got := fake.calls(t)
	if len(got) != 1 || !strings.HasPrefix(got[0], "kickstart -k gui/") || !strings.HasSuffix(got[0], "/"+serverLabel) {
		t.Errorf("restart calls = %v", got)
	}

	writeFile(t, plistPath(home), "v2")
	if err := a.startServer(); err != nil {
		t.Fatalf("startServer: %v", err)
	}
	got = fake.calls(t)[1:]
	if len(got) != 2 ||
		!strings.HasPrefix(got[0], "bootout gui/") || !strings.HasSuffix(got[0], "/"+serverLabel) ||
		!strings.HasPrefix(got[1], "bootstrap gui/") || !strings.HasSuffix(got[1], " "+plistPath(home)) {
		t.Errorf("reload calls = %v", got)
	}
}

func TestStartServerFailedReloadHealsOnTheNextRun(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	fake := newFakeLaunchctl(t, true)
	writeFile(t, plistPath(home), "v2")
	writeFile(t, markerFile(home), "v1")
	a := New(Options{SQLite: "~/utena/record.db"})
	fake.setBootstrapFailing(t, true)

	if err := a.startServer(); err == nil {
		t.Fatal("startServer succeeded with a failing bootstrap")
	}
	if got := readFile(t, markerFile(home)); got != "v1" {
		t.Errorf("loaded copy = %q after the failure, want v1", got)
	}

	fake.setBootstrapFailing(t, false)
	if err := a.startServer(); err != nil {
		t.Fatalf("second startServer: %v", err)
	}
	var got []string
	for _, c := range fake.calls(t) {
		got = append(got, strings.Fields(c)[0])
	}
	if strings.Join(got, " ") != "bootout bootstrap bootstrap" {
		t.Errorf("calls = %v, want bootout, bootstrap (failed), bootstrap", got)
	}
	if got := readFile(t, markerFile(home)); got != "v2" {
		t.Errorf("loaded copy = %q, want v2", got)
	}
}
