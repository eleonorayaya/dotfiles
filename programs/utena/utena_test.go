package utena

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/eleonorayaya/shizuku/app"
	"github.com/eleonorayaya/shizuku/pkg"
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

func TestRemoveOrphans(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := filepath.Join(home, ".config", "utena")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"daemon.json", "config.json"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("{}"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	for range 2 {
		if err := removeOrphans(); err != nil {
			t.Fatalf("removeOrphans: %v", err)
		}
	}

	if _, err := os.Stat(filepath.Join(dir, "daemon.json")); !os.IsNotExist(err) {
		t.Errorf("daemon.json: expected removed, got err %v", err)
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

func plistPath(home, label string) string {
	return filepath.Join(home, "Library", "LaunchAgents", label+".plist")
}

func markerFile(home, label string) string {
	return filepath.Join(home, ".config", "shizuku", label+".loaded.plist")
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

func TestGeneratePlists(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	result := generate(t, Options{SQLite: "~/utena/record.db"})

	if result.DestDir != "~/Library/LaunchAgents/" {
		t.Errorf("DestDir = %q", result.DestDir)
	}
	if len(result.FileMap) != 3 {
		t.Fatalf("FileMap = %v, want the server, bd and dolt plists", result.FileMap)
	}
	path := agentPath
	cases := map[string][]string{
		serverLabel: {
			"<string>" + serverLabel + "</string>",
			"<string>" + filepath.Join(home, "go", "bin", "utena") + "</string>",
			"<string>server</string>",
			"<string>--sqlite</string>",
			"<string>" + filepath.Join(home, "utena", "record.db") + "</string>",
			"<string>" + filepath.Join(home, "Library", "Logs", "utena-server.log") + "</string>",
			"<key>UTENA_WORK_SERVE_ADDR</key>\n\t\t<string>127.0.0.1:31412</string>",
		},
		bdLabel: {
			"<string>" + bdLabel + "</string>",
			"<string>" + filepath.Join(home, "go", "bin", "utena") + "</string>\n\t\t<string>server</string>\n\t\t<string>bd</string>\n\t</array>",
			"<key>UTENA_WORK_SERVE_ADDR</key>\n\t\t<string>127.0.0.1:31412</string>",
			"<string>" + filepath.Join(home, "Library", "Logs", "utena-bd.log") + "</string>",
		},
		doltLabel: {
			"<string>" + doltLabel + "</string>",
			"<string>/usr/bin/env</string>\n\t\t<string>dolt</string>\n\t\t<string>sql-server</string>\n\t\t<string>-H</string>\n\t\t<string>127.0.0.1</string>\n\t\t<string>-P</string>\n\t\t<string>31411</string>\n\t\t<string>--data-dir</string>\n\t\t<string>" + filepath.Join(home, "utena", "dolt") + "</string>",
			"<string>" + filepath.Join(home, "Library", "Logs", "utena-dolt.log") + "</string>",
			"the host must stay 127.0.0.1",
		},
	}
	for label, wants := range cases {
		t.Run(label, func(t *testing.T) {
			plist := readFile(t, result.FileMap[label+".plist"])
			var parsed struct{}
			if err := xml.Unmarshal([]byte(plist), &parsed); err != nil {
				t.Fatalf("plist is not XML: %v", err)
			}
			wants = append(wants,
				"<key>PATH</key>\n\t\t<string>"+path+"</string>",
				"<key>RunAtLoad</key>\n\t<true/>",
				"<key>KeepAlive</key>\n\t<true/>",
			)
			for _, want := range wants {
				if !strings.Contains(plist, want) {
					t.Errorf("plist lacks %q:\n%s", want, plist)
				}
			}
			if strings.Contains(plist, "~") {
				t.Errorf("plist has an unexpanded path:\n%s", plist)
			}
		})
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
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("config = %v, want %v", got, tc.want)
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
	if !strings.Contains(readFile(t, plistPath(home, serverLabel)), "--sqlite") {
		t.Error("plist not written")
	}
	if !strings.Contains(readFile(t, plistPath(home, doltLabel)), "sql-server") {
		t.Error("dolt plist not written")
	}
	if !strings.Contains(readFile(t, plistPath(home, bdLabel)), "<string>bd</string>") {
		t.Error("bd plist not written")
	}
	if !strings.Contains(readFile(t, liveConfig(home)), "http://127.0.0.1:8484") {
		t.Error("client config not written")
	}
	first := readFile(t, plistPath(home, serverLabel))
	if err := a.Sync(&app.Context{OutDir: t.TempDir()}); err != nil {
		t.Fatalf("Sync: %v", err)
	}
	if readFile(t, plistPath(home, serverLabel)) != first {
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

	for _, label := range []string{serverLabel, doltLabel, bdLabel} {
		if _, err := os.Stat(plistPath(home, label)); !os.IsNotExist(err) {
			t.Errorf("%s plist written without SQLite: %v", label, err)
		}
	}
	if !strings.Contains(readFile(t, liveConfig(home)), "https://utena.example") {
		t.Error("client config not written")
	}
}

type fakeLaunchctl struct {
	dir string
}

func newFakeLaunchctl(t *testing.T, loaded bool) *fakeLaunchctl {
	t.Helper()
	dir := t.TempDir()
	f := &fakeLaunchctl{dir: dir}
	writeFile(t, f.path("calls"), "")
	if loaded {
		for _, label := range []string{serverLabel, doltLabel, bdLabel} {
			writeFile(t, f.path("loaded."+label), "")
		}
	}
	script := "#!/bin/sh\n" +
		"d='" + dir + "'\n" +
		"[ \"$1\" = print ] || echo \"$@\" >> \"$d/calls\"\n" +
		"case \"$1\" in\n" +
		"bootstrap) l=${3##*/}; l=${l%.plist} ;;\n" +
		"*) l=${2##*/} ;;\n" +
		"esac\n" +
		"case \"$1\" in\n" +
		"print) [ -e \"$d/loaded.$l\" ] || exit 1 ;;\n" +
		"bootstrap) [ -e \"$d/fail.$l\" ] && exit 1; : > \"$d/loaded.$l\" ;;\n" +
		"bootout) rm -f \"$d/loaded.$l\" ;;\n" +
		"esac\n"
	bin := filepath.Join(dir, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "launchctl"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	if found, err := exec.LookPath("launchctl"); err != nil || filepath.Dir(found) != bin {
		t.Fatalf("launchctl resolves to %q (%v), want the fake in %s", found, err, bin)
	}
	return f
}

func (f *fakeLaunchctl) path(name string) string {
	return filepath.Join(f.dir, name)
}

func (f *fakeLaunchctl) calls(t *testing.T) []string {
	t.Helper()
	var out []string
	for _, line := range strings.Split(readFile(t, f.path("calls")), "\n") {
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}

func (f *fakeLaunchctl) names(t *testing.T) []string {
	t.Helper()
	var out []string
	for _, c := range f.calls(t) {
		out = append(out, strings.Fields(c)[0])
	}
	return out
}

func (f *fakeLaunchctl) setBootstrapFailing(t *testing.T, label string, failing bool) {
	t.Helper()
	if failing {
		writeFile(t, f.path("fail."+label), "")
		return
	}
	if err := os.Remove(f.path("fail." + label)); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
}

func TestStartAgent(t *testing.T) {
	cases := map[string]struct {
		restart  bool
		loaded   bool
		copy     string
		plist    string
		want     []string
		wantCopy string
	}{
		"plist missing":                    {restart: true},
		"not loaded":                       {restart: true, plist: "v1", want: []string{"bootstrap"}, wantCopy: "v1"},
		"not loaded, stale copy":           {restart: true, plist: "v2", copy: "v1", want: []string{"bootstrap"}, wantCopy: "v2"},
		"loaded and unchanged, restart":    {restart: true, loaded: true, plist: "v1", copy: "v1", want: []string{"kickstart"}, wantCopy: "v1"},
		"loaded and unchanged, no restart": {loaded: true, plist: "v1", copy: "v1", wantCopy: "v1"},
		"loaded and changed":               {loaded: true, plist: "v2", copy: "v1", want: []string{"bootout", "bootstrap"}, wantCopy: "v2"},
		"loaded and copy missing":          {restart: true, loaded: true, plist: "v1", want: []string{"bootout", "bootstrap"}, wantCopy: "v1"},
	}
	for _, label := range []string{serverLabel, doltLabel} {
		for name, tc := range cases {
			t.Run(label+"/"+name, func(t *testing.T) {
				home := t.TempDir()
				t.Setenv("HOME", home)
				fake := newFakeLaunchctl(t, tc.loaded)
				if tc.plist != "" {
					writeFile(t, plistPath(home, label), tc.plist)
				}
				if tc.copy != "" {
					writeFile(t, markerFile(home, label), tc.copy)
				}

				if err := startAgent(label, tc.restart); err != nil {
					t.Fatalf("startAgent: %v", err)
				}

				if got := fake.names(t); strings.Join(got, " ") != strings.Join(tc.want, " ") {
					t.Errorf("launchctl calls = %v, want %v", got, tc.want)
				}
				gotCopy := ""
				if data, err := os.ReadFile(markerFile(home, label)); err == nil {
					gotCopy = string(data)
				}
				if gotCopy != tc.wantCopy {
					t.Errorf("loaded copy = %q, want %q", gotCopy, tc.wantCopy)
				}
			})
		}
	}
}

func TestStartAgentCallArguments(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	fake := newFakeLaunchctl(t, true)
	writeFile(t, plistPath(home, doltLabel), "v1")
	writeFile(t, markerFile(home, doltLabel), "v1")

	if err := startAgent(doltLabel, true); err != nil {
		t.Fatalf("startAgent: %v", err)
	}
	got := fake.calls(t)
	if len(got) != 1 || !strings.HasPrefix(got[0], "kickstart -k gui/") || !strings.HasSuffix(got[0], "/"+doltLabel) {
		t.Errorf("restart calls = %v", got)
	}

	writeFile(t, plistPath(home, doltLabel), "v2")
	if err := startAgent(doltLabel, true); err != nil {
		t.Fatalf("startAgent: %v", err)
	}
	got = fake.calls(t)[1:]
	if len(got) != 2 ||
		!strings.HasPrefix(got[0], "bootout gui/") || !strings.HasSuffix(got[0], "/"+doltLabel) ||
		!strings.HasPrefix(got[1], "bootstrap gui/") || !strings.HasSuffix(got[1], " "+plistPath(home, doltLabel)) {
		t.Errorf("reload calls = %v", got)
	}
}

func TestStartAgentFailedReloadHealsOnTheNextRun(t *testing.T) {
	for _, label := range []string{serverLabel, doltLabel} {
		t.Run(label, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			fake := newFakeLaunchctl(t, true)
			writeFile(t, plistPath(home, label), "v2")
			writeFile(t, markerFile(home, label), "v1")
			fake.setBootstrapFailing(t, label, true)

			if err := startAgent(label, true); err == nil {
				t.Fatal("startAgent succeeded with a failing bootstrap")
			}
			if got := readFile(t, markerFile(home, label)); got != "v1" {
				t.Errorf("loaded copy = %q after the failure, want v1", got)
			}

			fake.setBootstrapFailing(t, label, false)
			if err := startAgent(label, true); err != nil {
				t.Fatalf("second startAgent: %v", err)
			}
			if got := fake.names(t); strings.Join(got, " ") != "bootout bootstrap bootstrap" {
				t.Errorf("calls = %v, want bootout, bootstrap (failed), bootstrap", got)
			}
			if got := readFile(t, markerFile(home, label)); got != "v2" {
				t.Errorf("loaded copy = %q, want v2", got)
			}
		})
	}
}

func setUpgrading(t *testing.T, on bool) {
	t.Helper()
	if err := pkg.SetUpgrade(on); err != nil {
		t.Fatalf("SetUpgrade: %v", err)
	}
	t.Cleanup(func() { _ = pkg.SetUpgrade(false) })
}

func TestStartAgents(t *testing.T) {
	opts := Options{SQLite: "~/utena/record.db"}

	t.Run("no sqlite option", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("HOME", home)
		fake := newFakeLaunchctl(t, false)
		writeFile(t, plistPath(home, serverLabel), "v1")

		if err := New(Options{}).startAgents(); err != nil {
			t.Fatalf("startAgents: %v", err)
		}

		if got := fake.calls(t); len(got) != 0 {
			t.Errorf("launchctl calls = %v, want none", got)
		}
	})

	t.Run("nothing loaded starts dolt, bd, then the server", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("HOME", home)
		fake := newFakeLaunchctl(t, false)
		writeFile(t, plistPath(home, doltLabel), "d1")
		writeFile(t, plistPath(home, bdLabel), "b1")
		writeFile(t, plistPath(home, serverLabel), "s1")

		if err := New(opts).startAgents(); err != nil {
			t.Fatalf("startAgents: %v", err)
		}

		got := fake.calls(t)
		if len(got) != 3 || !strings.HasSuffix(got[0], " "+plistPath(home, doltLabel)) ||
			!strings.HasSuffix(got[1], " "+plistPath(home, bdLabel)) || !strings.HasSuffix(got[2], " "+plistPath(home, serverLabel)) {
			t.Errorf("calls = %v, want bootstrap dolt, bd, then the server", got)
		}
		if readFile(t, markerFile(home, doltLabel)) != "d1" || readFile(t, markerFile(home, bdLabel)) != "b1" || readFile(t, markerFile(home, serverLabel)) != "s1" {
			t.Error("markers not written for every agent")
		}
	})

	for name, tc := range map[string]struct {
		upgrading bool
		wantDolt  bool
	}{
		"install restarts bd and the server": {},
		"upgrade restarts all three":         {upgrading: true, wantDolt: true},
	} {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			setUpgrading(t, tc.upgrading)
			fake := newFakeLaunchctl(t, true)
			for _, label := range []string{doltLabel, bdLabel, serverLabel} {
				writeFile(t, plistPath(home, label), "v1")
				writeFile(t, markerFile(home, label), "v1")
			}

			if err := New(opts).startAgents(); err != nil {
				t.Fatalf("startAgents: %v", err)
			}

			got := fake.calls(t)
			want := 2
			if tc.wantDolt {
				want = 3
			}
			if len(got) != want || !strings.HasSuffix(got[len(got)-2], "/"+bdLabel) || !strings.HasSuffix(got[len(got)-1], "/"+serverLabel) {
				t.Fatalf("calls = %v, want bd then the server last", got)
			}
			if tc.wantDolt && !strings.HasSuffix(got[0], "/"+doltLabel) {
				t.Errorf("calls = %v, want dolt first", got)
			}
		})
	}

	t.Run("a failing dolt still tries the server", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("HOME", home)
		fake := newFakeLaunchctl(t, false)
		fake.setBootstrapFailing(t, doltLabel, true)
		writeFile(t, plistPath(home, doltLabel), "d1")
		writeFile(t, plistPath(home, bdLabel), "b1")
		writeFile(t, plistPath(home, serverLabel), "s1")

		if err := New(opts).startAgents(); err == nil {
			t.Fatal("startAgents succeeded with a failing dolt bootstrap")
		}

		if got := fake.calls(t); len(got) != 3 {
			t.Errorf("calls = %v, want a bootstrap attempt for each agent", got)
		}
		if got := readFile(t, markerFile(home, serverLabel)); got != "s1" {
			t.Errorf("server marker = %q, want s1: the server should have loaded", got)
		}
		if _, err := os.Stat(markerFile(home, doltLabel)); !os.IsNotExist(err) {
			t.Errorf("dolt marker written after a failed bootstrap: %v", err)
		}
	})
}

func TestAgentConfigExcludesUtenaFromTheSandboxAndAllowsOnlyItsSafeCommands(t *testing.T) {
	cfg := New(Options{}).AgentConfig()

	if !slices.Equal(cfg.SandboxExcludedCommands, []string{"utena *"}) {
		t.Errorf("SandboxExcludedCommands = %v", cfg.SandboxExcludedCommands)
	}
	if len(cfg.AllowedBashCommands) != 0 || len(cfg.SandboxAllowedDomains) != 0 {
		t.Errorf("unexpected allows %v or domains %v", cfg.AllowedBashCommands, cfg.SandboxAllowedDomains)
	}
	if len(cfg.SafeBashCommands) != 16 {
		t.Errorf("SafeBashCommands has %d entries, want 16", len(cfg.SafeBashCommands))
	}
	for _, entry := range cfg.SafeBashCommands {
		if !strings.HasPrefix(entry, "utena ") || !strings.HasSuffix(entry, ":*") {
			t.Errorf("entry %q is not a utena PREFIX:* entry", entry)
		}
		for _, destructive := range []string{" rm", " stop", " run", " pane send", " config", " login", " logout", " server", " assign", " move"} {
			if strings.Contains(entry, destructive) {
				t.Errorf("entry %q names a destructive command (%s)", entry, destructive)
			}
		}
	}
}

func TestAgentConfigAllowsTheServerHostFromTheServerURL(t *testing.T) {
	cases := map[string]struct {
		url  string
		want []string
	}{
		"url with port and path": {"https://server.example:8443/", []string{"server.example"}},
		"plain https":            {"https://server.example", []string{"server.example"}},
		"http with a path":       {"http://server.example/api/v1", []string{"server.example"}},
		"unset":                  {"", nil},
		"scheme-less":            {"server.example:8443", nil},
		"no host":                {"https://", nil},
		"only a port":            {"https://:8443", nil},
		"malformed":              {"https://server.example:port", nil},
		"control characters":     {"https://server\n.example", nil},
		"space in the host":      {"https://server .example", nil},
		"ipv6 literal":           {"https://[::1]:8443/", nil},
		"other scheme":           {"ftp://server.example", nil},
		"wildcard":               {"https://*.example", nil},
		"work profile loopback":  {"http://127.0.0.1:8484", nil},
		"localhost":              {"https://localhost", nil},
		"localhost upper case":   {"https://LOCALHOST:8484", nil},
		"ipv4 address":           {"https://203.0.113.5", nil},
		"short ipv4 form":        {"https://127.1", nil},
		"numeric ipv4":           {"https://2130706433", nil},
		"trailing dot":           {"https://server.example.", nil},
		"underscore":             {"https://my_server.example", nil},
		"non-ascii":              {"https://s\xc3\xa9rver.example", nil},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got := New(Options{ServerURL: tc.url}).AgentConfig().SandboxAllowedDomains
			if !slices.Equal(got, tc.want) {
				t.Errorf("SandboxAllowedDomains = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestAgentConfigRegistersTheUtenaPluginFromNext(t *testing.T) {
	cfg := New(Options{}).AgentConfig()

	want := map[string]app.Marketplace{"utena": {Repo: "eleonorayaya/utena", Ref: "next"}}
	if !reflect.DeepEqual(cfg.Marketplaces, want) {
		t.Errorf("Marketplaces = %v, want %v", cfg.Marketplaces, want)
	}
	if !slices.Equal(cfg.Plugins, []string{"utena@utena"}) {
		t.Errorf("Plugins = %v", cfg.Plugins)
	}
}

var themeRoles = []string{
	"bg", "bg-raised", "text-strong", "text", "text-secondary", "text-muted", "text-faint",
	"brand", "on-brand", "needs", "new", "mark",
	"done", "progress", "working", "blocked", "sentback", "external",
	"link", "code", "heading", "added", "removed", "modified", "error", "on-error", "cursor",
	"bg-selected", "border-focus", "text-time", "brand-alt", "review", "paused", "path", "emph", "success", "on-success", "warning", "on-warning", "info", "on-info", "tertiary", "on-tertiary", "secondary", "on-secondary", "on-cursor",
}

var themeLegacyKeys = []string{
	"accent", "accent_alt", "text", "muted", "faint", "border", "selection", "bar", "on_accent",
	"wait", "blocked", "working", "ok", "done", "error",
}

type themeFileContent struct {
	Name   string            `json:"name"`
	Base   string            `json:"base"`
	Tokens map[string]string `json:"tokens"`
}

func generateTheme(t *testing.T, theme styles.Theme) themeFileContent {
	t.Helper()
	ctx := &app.Context{OutDir: t.TempDir(), Styles: styles.New(styles.WithTheme(theme))}
	_, themePath, err := New(Options{}).generateFiles(ctx)
	if err != nil {
		t.Fatalf("generateFiles: %v", err)
	}
	var got themeFileContent
	if err := json.Unmarshal([]byte(readFile(t, themePath)), &got); err != nil {
		t.Fatalf("theme.json is not JSON: %v", err)
	}
	return got
}

func TestThemeJSON_EveryThemeFillsEveryToken(t *testing.T) {
	for _, theme := range themes.All {
		t.Run(theme.Name, func(t *testing.T) {
			got := generateTheme(t, theme)
			if got.Name != theme.Name || got.Base != theme.Type {
				t.Errorf("name, base = %q, %q; want %q, %q", got.Name, got.Base, theme.Name, theme.Type)
			}
			for _, key := range append(append([]string{}, themeRoles...), themeLegacyKeys...) {
				if v := got.Tokens[key]; !regexp.MustCompile(`^#[0-9a-fA-F]{6}$`).MatchString(v) {
					t.Errorf("token %q = %q, want #rrggbb", key, v)
				}
			}
		})
	}
}

func TestThemeJSON_RolesMapToTheirFields(t *testing.T) {
	c := themes.Sylveon.WithDefaults().Colors
	got := generateTheme(t, themes.Sylveon).Tokens
	want := map[string]string{
		"bg": c.Surface, "bg-raised": c.SurfaceVariant, "text-strong": c.TextOnSurfaceEmphasis,
		"text": c.TextOnSurface, "text-secondary": c.TextOnSurfaceVariant, "text-muted": c.TextOnSurfaceVariant,
		"text-faint": c.TextOnSurfaceMuted, "brand": c.Primary, "on-brand": c.TextOnPrimary,
		"needs": c.Primary, "new": c.Accent, "mark": c.Tertiary, "done": c.Success, "progress": c.Info,
		"working": c.Success, "blocked": c.Error, "sentback": c.Warning, "external": c.Tertiary,
		"link": c.Link, "code": c.InlineCode, "heading": c.Primary, "added": c.Added,
		"removed": c.Removed, "modified": c.Modified, "error": c.Error, "on-error": c.TextOnError,
		"cursor":      c.Cursor,
		"bg-selected": c.SurfaceHighlight, "border-focus": c.Primary, "text-time": c.TextOnSurfaceVariant, "brand-alt": c.PrimaryVariant, "review": c.Primary, "paused": c.TextOnSurfaceMuted, "path": c.Path, "emph": c.Emphasis, "success": c.Success, "on-success": c.TextOnSuccess, "warning": c.Warning, "on-warning": c.TextOnWarning, "info": c.Info, "on-info": c.TextOnInfo, "tertiary": c.Tertiary, "on-tertiary": c.TextOnTertiary, "secondary": c.Secondary, "on-secondary": c.TextOnSecondary, "on-cursor": c.CursorText,
		"accent": c.Primary, "accent_alt": c.Tertiary, "muted": c.TextOnSurfaceVariant,
		"faint": c.TextOnSurfaceMuted, "border": c.SurfaceBorder, "selection": c.SurfaceHighlight,
		"bar": c.SurfaceVariant, "on_accent": c.TextOnPrimary, "wait": c.Primary, "ok": c.Success,
	}
	for key, value := range want {
		if got[key] != value {
			t.Errorf("token %q = %q, want %q", key, got[key], value)
		}
	}
}

func luminance(t *testing.T, hex string) float64 {
	t.Helper()
	var r, g, b int
	if _, err := fmt.Sscanf(hex, "#%02x%02x%02x", &r, &g, &b); err != nil {
		t.Fatalf("colour %q: %v", hex, err)
	}
	lin := func(v int) float64 {
		c := float64(v) / 255
		if c <= 0.03928 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(r) + 0.7152*lin(g) + 0.0722*lin(b)
}

func contrast(t *testing.T, a, b string) float64 {
	t.Helper()
	x, y := luminance(t, a), luminance(t, b)
	if x < y {
		x, y = y, x
	}
	return (x + 0.05) / (y + 0.05)
}

func TestSylveonMutedTextContrast(t *testing.T) {
	c := themes.Sylveon.Colors
	surfaces := map[string]string{
		"Surface": c.Surface, "SurfaceVariant": c.SurfaceVariant, "SurfaceHighlight": c.SurfaceHighlight,
	}
	for name, surface := range surfaces {
		for field, fg := range map[string]string{"TextOnSurfaceMuted": c.TextOnSurfaceMuted, "TextOnSurfaceVariant": c.TextOnSurfaceVariant} {
			ratio := contrast(t, fg, surface)
			t.Logf("%s on %s: %.2f:1", field, name, ratio)
			if ratio < 4.5 {
				t.Errorf("%s on %s = %.2f:1, want at least 4.5:1", field, name, ratio)
			}
		}
	}
}

func TestSyncWritesTheTheme(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(home, "gitconfig"))
	ctx := &app.Context{OutDir: t.TempDir(), Styles: styles.New(styles.WithTheme(themes.Sylveon))}

	for range 2 {
		if err := New(Options{}).Sync(ctx); err != nil {
			t.Fatalf("Sync: %v", err)
		}
		ctx.OutDir = t.TempDir()
	}

	var got themeFileContent
	raw := readFile(t, filepath.Join(home, ".config", "utena", "theme.json"))
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatalf("theme.json: %v", err)
	}
	if got.Name != "sylveon" || got.Tokens["brand"] != themes.Sylveon.Colors.Primary {
		t.Errorf("theme.json = %s", raw)
	}
}

func TestPlistsAreNotSyncedWithTheTheme(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	result := generate(t, Options{SQLite: "~/utena/record.db"})
	if _, ok := result.FileMap["theme.json"]; ok {
		t.Errorf("theme.json is in the LaunchAgents file map: %v", result.FileMap)
	}
}
