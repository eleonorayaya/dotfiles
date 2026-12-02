package utena

import (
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

	fake := &fakeLaunchctl{loadedLabels: map[string]bool{}}
	a := New(Options{})
	a.launchctl = fake
	if err := a.Sync(&app.Context{OutDir: t.TempDir()}); err != nil {
		t.Fatalf("Sync: %v", err)
	}
	if len(fake.calls) != 0 {
		t.Errorf("launchctl calls = %v, want none with the option off", fake.calls)
	}

	if _, err := os.Stat(filepath.Join(dir, "daemon.json")); !os.IsNotExist(err) {
		t.Errorf("expected daemon.json removed, got err %v", err)
	}
	if got := gitConfigGetAll(t, "hook.utena.command"); got != nil {
		t.Errorf("hook.utena.command = %v, want unset", got)
	}
}
