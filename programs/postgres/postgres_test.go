package postgres

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/eleonorayaya/shizuku/pkg"
)

type fake struct {
	t          *testing.T
	home       string
	prefix     string
	loaded     map[string]bool
	calls      []string
	stdins     map[string]string
	brewErr    error
	initdbErr  error
	singleErr  error
	bootstrapN int
	bootstrapE error
	installed  []pkg.Spec
	upgrading  bool
}

func (f *fake) run(stdin, name string, args ...string) ([]byte, error) {
	call := filepath.Base(name) + " " + strings.Join(args, " ")
	f.calls = append(f.calls, call)
	if stdin != "" {
		f.stdins[call] = stdin
	}
	switch filepath.Base(name) {
	case "brew":
		if f.brewErr != nil {
			return nil, f.brewErr
		}
		return []byte(f.prefix + "\n"), nil
	case "initdb":
		if f.initdbErr != nil {
			return nil, f.initdbErr
		}
		dir := args[len(args)-1]
		if err := os.Mkdir(dir, 0o700); err != nil {
			f.t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "PG_VERSION"), []byte("17\n"), 0o600); err != nil {
			f.t.Fatal(err)
		}
		return nil, nil
	case "postgres":
		return nil, f.singleErr
	case "launchctl":
		switch args[0] {
		case "print":
			if f.loaded[filepath.Base(args[1])] {
				return nil, nil
			}
			return nil, errors.New("not found")
		case "bootout":
			delete(f.loaded, filepath.Base(args[1]))
		case "bootstrap":
			f.bootstrapN++
			if f.bootstrapE != nil {
				return nil, f.bootstrapE
			}
			f.loaded[strings.TrimSuffix(filepath.Base(args[2]), ".plist")] = true
		}
		return nil, nil
	}
	f.t.Fatalf("unexpected command %s", call)
	return nil, nil
}

func (f *fake) mutating() []string {
	var out []string
	for _, c := range f.calls {
		if strings.HasPrefix(c, "launchctl ") && !strings.HasPrefix(c, "launchctl print") {
			out = append(out, c)
		}
	}
	return out
}

func (f *fake) count(prefix string) int {
	n := 0
	for _, c := range f.calls {
		if strings.HasPrefix(c, prefix) {
			n++
		}
	}
	return n
}

func (f *fake) plistPath() string {
	return filepath.Join(f.home, "Library", "LaunchAgents", label+".plist")
}

func (f *fake) dataDir() string {
	return dataDir(f.home)
}

func newFake(t *testing.T) (*App, *fake) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	prefix := filepath.Join(t.TempDir(), "opt", formula)
	if err := os.MkdirAll(filepath.Join(prefix, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(prefix, "bin", "postgres"), []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	f := &fake{t: t, home: home, prefix: prefix, loaded: map[string]bool{}, stdins: map[string]string{}}
	a := New()
	a.run = f.run
	a.install = func(s pkg.Spec) error {
		f.installed = append(f.installed, s)
		return nil
	}
	a.upgrading = func() (bool, error) { return f.upgrading, nil }
	a.uid = 501
	a.retryDelay = 0
	return a, f
}

func TestPostgresPlist(t *testing.T) {
	job := postgresAgent("/Users/me", "/opt/homebrew/opt/postgresql@17")
	got, err := job.Marshal()
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	path := filepath.Join("testdata", "postgres.plist")
	if os.Getenv("UPDATE_GOLDEN") != "" {
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Errorf("postgres.plist mismatch\ngot:\n%s\nwant:\n%s", got, want)
	}
	if strings.Contains(string(got), "Cellar") {
		t.Errorf("plist uses a Cellar path: %s", got)
	}
}

func TestConstantsMatchTheUtenaServerURL(t *testing.T) {
	golden, err := os.ReadFile(filepath.Join("..", "utena", "testdata", "utena-server.plist"))
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`postgres://([^@/]+)@localhost:(\d+)/([^?<]+)`).FindSubmatch(golden)
	if m == nil {
		t.Fatalf("no database URL in utena-server.plist:\n%s", golden)
	}
	if string(m[1]) != role {
		t.Errorf("role = %q, utena server uses %q", role, m[1])
	}
	if string(m[2]) != strconv.Itoa(port) {
		t.Errorf("port = %d, utena server uses %s", port, m[2])
	}
	if string(m[3]) != database {
		t.Errorf("database = %q, utena server uses %q", database, m[3])
	}
}

func TestSyncFirstInitializesAndBootstrapsTheCluster(t *testing.T) {
	a, f := newFake(t)

	if err := a.Sync(nil); err != nil {
		t.Fatalf("Sync: %v", err)
	}

	tmp := f.dataDir() + ".tmp"
	initdb := "initdb -U utena --auth=trust -E UTF8 --locale=en_US.UTF-8 -D " + tmp
	single := "postgres --single -c exit_on_error=on -D " + tmp + " postgres"
	want := []string{"brew --prefix postgresql@17", initdb, single}
	for i, w := range want {
		if i >= len(f.calls) || f.calls[i] != w {
			t.Fatalf("call %d: got %v, want %q", i, f.calls, w)
		}
	}
	if got := f.stdins[single]; got != "CREATE DATABASE utena;\n" {
		t.Errorf("single-user stdin = %q", got)
	}
	if _, err := os.Stat(filepath.Join(f.dataDir(), "PG_VERSION")); err != nil {
		t.Errorf("cluster not moved into place: %v", err)
	}
	if _, err := os.Stat(tmp); !os.IsNotExist(err) {
		t.Errorf("tmp dir still exists: %v", err)
	}
	plist, err := os.ReadFile(f.plistPath())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(plist), filepath.Join(f.prefix, "bin", "postgres")) {
		t.Errorf("plist does not use the prefix binary:\n%s", plist)
	}
	wantMut := []string{
		"launchctl bootout gui/501/" + label,
		"launchctl bootstrap gui/501 " + f.plistPath(),
	}
	if got := f.mutating(); strings.Join(got, "|") != strings.Join(wantMut, "|") {
		t.Errorf("launchctl mutations = %v, want %v", got, wantMut)
	}
}

func TestSyncFailedCreateLeavesNoDataDirAndTheNextSyncRetries(t *testing.T) {
	a, f := newFake(t)
	f.singleErr = errors.New("boom")

	if err := a.Sync(nil); err == nil {
		t.Fatal("Sync succeeded despite the failing CREATE DATABASE")
	}
	if _, err := os.Stat(f.dataDir()); !os.IsNotExist(err) {
		t.Errorf("data dir exists after a failed init: %v", err)
	}
	if _, err := os.Stat(f.plistPath()); !os.IsNotExist(err) {
		t.Errorf("plist written after a failed init: %v", err)
	}
	if len(f.mutating()) != 0 {
		t.Errorf("launchctl touched after a failed init: %v", f.mutating())
	}

	f.singleErr = nil
	if err := a.Sync(nil); err != nil {
		t.Fatalf("second Sync: %v", err)
	}
	if got := f.count("initdb "); got != 2 {
		t.Errorf("initdb ran %d times, want 2", got)
	}
	if _, err := os.Stat(filepath.Join(f.dataDir(), "PG_VERSION")); err != nil {
		t.Errorf("cluster missing after the retry: %v", err)
	}
}

func TestSyncFailedInitdbIsAnError(t *testing.T) {
	a, f := newFake(t)
	f.initdbErr = errors.New("boom")

	if err := a.Sync(nil); err == nil {
		t.Fatal("Sync succeeded despite the failing initdb")
	}
	if f.count("postgres --single") != 0 {
		t.Errorf("single-user mode ran after a failed initdb: %v", f.calls)
	}
}

func TestSyncClearsAStaleTmpDir(t *testing.T) {
	a, f := newFake(t)
	stale := filepath.Join(f.dataDir() + ".tmp")
	if err := os.MkdirAll(stale, 0o700); err != nil {
		t.Fatal(err)
	}
	junk := filepath.Join(stale, "junk")
	if err := os.WriteFile(junk, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := a.Sync(nil); err != nil {
		t.Fatalf("Sync: %v", err)
	}
	if _, err := os.Stat(filepath.Join(f.dataDir(), "junk")); !os.IsNotExist(err) {
		t.Errorf("stale content survived into the data dir: %v", err)
	}
	if _, err := os.Stat(filepath.Join(f.dataDir(), "PG_VERSION")); err != nil {
		t.Errorf("cluster missing: %v", err)
	}
}

func TestSyncExistingClusterSkipsInit(t *testing.T) {
	a, f := newFake(t)
	if err := os.MkdirAll(f.dataDir(), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.dataDir(), "PG_VERSION"), []byte("17\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := a.Sync(nil); err != nil {
		t.Fatalf("Sync: %v", err)
	}
	if f.count("initdb ") != 0 || f.count("postgres --single") != 0 {
		t.Errorf("init ran for an existing cluster: %v", f.calls)
	}
	if !f.loaded[label] {
		t.Error("agent not loaded")
	}
}

func TestSyncSecondTimeMakesNoLaunchctlChanges(t *testing.T) {
	a, f := newFake(t)
	if err := a.Sync(nil); err != nil {
		t.Fatalf("first Sync: %v", err)
	}
	before := len(f.mutating())

	if err := a.Sync(nil); err != nil {
		t.Fatalf("second Sync: %v", err)
	}
	if got := len(f.mutating()); got != before {
		t.Errorf("second Sync mutated launchctl: %v", f.mutating()[before:])
	}
	if got := f.count("initdb "); got != 1 {
		t.Errorf("initdb ran %d times, want 1", got)
	}
}

func TestSyncChangedPlistIsReloaded(t *testing.T) {
	a, f := newFake(t)
	if err := a.Sync(nil); err != nil {
		t.Fatalf("first Sync: %v", err)
	}
	if err := os.WriteFile(f.plistPath(), []byte("stale"), 0o644); err != nil {
		t.Fatal(err)
	}
	before := len(f.mutating())

	if err := a.Sync(nil); err != nil {
		t.Fatalf("second Sync: %v", err)
	}
	got := f.mutating()[before:]
	if len(got) != 2 || !strings.HasPrefix(got[0], "launchctl bootout") || !strings.HasPrefix(got[1], "launchctl bootstrap") {
		t.Errorf("mutations = %v, want bootout then bootstrap", got)
	}
	plist, err := os.ReadFile(f.plistPath())
	if err != nil {
		t.Fatal(err)
	}
	if string(plist) == "stale" {
		t.Error("plist not rewritten")
	}
}

func TestSyncUnloadedAgentIsBootstrappedAgain(t *testing.T) {
	a, f := newFake(t)
	if err := a.Sync(nil); err != nil {
		t.Fatalf("first Sync: %v", err)
	}
	delete(f.loaded, label)
	before := len(f.mutating())

	if err := a.Sync(nil); err != nil {
		t.Fatalf("second Sync: %v", err)
	}
	if got := f.mutating()[before:]; len(got) != 2 {
		t.Errorf("mutations = %v, want bootout and bootstrap", got)
	}
	if !f.loaded[label] {
		t.Error("agent not loaded")
	}
}

func TestSyncMissingBinaryWarnsAndWritesNothing(t *testing.T) {
	a, f := newFake(t)
	if err := os.Remove(filepath.Join(f.prefix, "bin", "postgres")); err != nil {
		t.Fatal(err)
	}

	if err := a.Sync(nil); err != nil {
		t.Fatalf("Sync: %v", err)
	}
	if len(f.calls) != 1 {
		t.Errorf("calls = %v, want only brew --prefix", f.calls)
	}
	if _, err := os.Stat(filepath.Join(f.home, "Library")); !os.IsNotExist(err) {
		t.Errorf("Sync created files under HOME: %v", err)
	}
}

func TestSyncBrewFailureIsAnError(t *testing.T) {
	a, f := newFake(t)
	f.brewErr = errors.New("no brew")

	if err := a.Sync(nil); err == nil {
		t.Fatal("Sync succeeded without brew")
	}
	if _, err := os.Stat(filepath.Join(f.home, "Library")); !os.IsNotExist(err) {
		t.Errorf("Sync created files under HOME: %v", err)
	}
}

func TestSyncFailingBootstrapIsAnError(t *testing.T) {
	a, f := newFake(t)
	f.bootstrapE = errors.New("boom")

	err := a.Sync(nil)
	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("Sync error = %v, want one wrapping boom", err)
	}
	if f.bootstrapN != bootstrapAttempts {
		t.Errorf("bootstrap attempts = %d, want %d", f.bootstrapN, bootstrapAttempts)
	}
}

func TestSyncCreatesTheParentDirBeforeInitdb(t *testing.T) {
	a, f := newFake(t)
	parent := filepath.Dir(f.dataDir())
	if _, err := os.Stat(parent); !os.IsNotExist(err) {
		t.Fatalf("parent dir already exists: %v", err)
	}

	if err := a.Sync(nil); err != nil {
		t.Fatalf("Sync: %v", err)
	}
	if info, err := os.Stat(parent); err != nil || !info.IsDir() {
		t.Errorf("parent dir missing: %v", err)
	}
	info, err := os.Stat(f.dataDir())
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o700 {
		t.Errorf("data dir mode = %v, want 0700", info.Mode().Perm())
	}
}

func TestInstall(t *testing.T) {
	cases := []struct {
		name      string
		upgrading bool
		loaded    bool
		kickstart bool
	}{
		{"plain install leaves a running server alone", false, true, false},
		{"upgrade restarts a loaded server", true, true, true},
		{"upgrade with the agent not loaded starts nothing", true, false, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a, f := newFake(t)
			f.upgrading = c.upgrading
			if c.loaded {
				f.loaded[label] = true
			}

			if err := a.Install(nil); err != nil {
				t.Fatalf("Install: %v", err)
			}
			if len(f.installed) != 1 || f.installed[0] != (pkg.Spec{Brew: formula}) {
				t.Errorf("installed = %+v, want one brew spec for %s", f.installed, formula)
			}
			want := "launchctl kickstart -k gui/501/" + label
			if got := f.count(want) == 1; got != c.kickstart {
				t.Errorf("kickstart = %v, want %v (calls %v)", got, c.kickstart, f.calls)
			}
		})
	}
}

func TestInstallFailureIsAnError(t *testing.T) {
	a, f := newFake(t)
	a.install = func(pkg.Spec) error { return errors.New("brew failed") }

	if err := a.Install(nil); err == nil {
		t.Fatal("Install succeeded")
	}
	if len(f.calls) != 0 {
		t.Errorf("calls after failed install: %v", f.calls)
	}
}
