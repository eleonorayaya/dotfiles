package utena

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eleonorayaya/shizuku/util/launchd"
)

type fakeLaunchctl struct {
	loadedLabels map[string]bool
	calls        []string
	bootstrapErr error
}

func (f *fakeLaunchctl) loaded(label string) bool {
	f.calls = append(f.calls, "loaded "+label)
	return f.loadedLabels[label]
}

func (f *fakeLaunchctl) bootout(label string) {
	f.calls = append(f.calls, "bootout "+label)
	delete(f.loadedLabels, label)
}

func (f *fakeLaunchctl) bootstrap(plistPath string) error {
	f.calls = append(f.calls, "bootstrap "+filepath.Base(plistPath))
	if f.bootstrapErr != nil {
		return f.bootstrapErr
	}
	label := strings.TrimSuffix(filepath.Base(plistPath), ".plist")
	f.loadedLabels[label] = true
	return nil
}

func (f *fakeLaunchctl) kickstart(label string) error {
	f.calls = append(f.calls, "kickstart "+label)
	return nil
}

func (f *fakeLaunchctl) mutating() []string {
	var out []string
	for _, c := range f.calls {
		if !strings.HasPrefix(c, "loaded ") {
			out = append(out, c)
		}
	}
	return out
}

type fixture struct {
	app  *App
	fake *fakeLaunchctl
	home string
}

func newFake(t *testing.T, opts Options) *fixture {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(home, "gitconfig"))
	fake := &fakeLaunchctl{loadedLabels: map[string]bool{}}
	a := New(opts)
	a.launchctl = fake
	a.retryDelay = 0
	return &fixture{app: a, fake: fake, home: home}
}

func (f *fixture) installUtena(t *testing.T) {
	t.Helper()
	path := utenaBinary(f.home)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
}

func (f *fixture) plistPath(label string) string {
	return filepath.Join(f.home, "Library", "LaunchAgents", label+".plist")
}

func compareGolden(t *testing.T, name string, got []byte) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if os.Getenv("UPDATE_GOLDEN") != "" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Errorf("%s mismatch\ngot:\n%s\nwant:\n%s", name, got, want)
	}
}

func mustMarshal(t *testing.T, j launchd.Job) []byte {
	t.Helper()
	out, err := j.Marshal()
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	return out
}

func TestServerPlist(t *testing.T) {
	job := serverAgent("/Users/me")
	got, err := job.Marshal()
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	compareGolden(t, "utena-server.plist", got)
	if _, ok := job.EnvironmentVariables["PATH"]; ok {
		t.Errorf("server job sets PATH: %v", job.EnvironmentVariables)
	}
}

func TestSyncAgentReturnsMarshalErrorBeforeTouchingAnything(t *testing.T) {
	f := newFake(t, Options{RecordService: true})

	err := f.app.syncAgent(f.home, launchd.Job{})

	if err == nil || !strings.Contains(err.Error(), "Label") {
		t.Fatalf("syncAgent error = %v, want one naming Label", err)
	}
	if len(f.fake.calls) != 0 {
		t.Errorf("launchctl calls = %v, want none", f.fake.calls)
	}
	if entries, _ := os.ReadDir(filepath.Join(f.home, "Library")); len(entries) != 0 {
		t.Errorf("files created under Library: %v", entries)
	}
}

func TestSyncOptionOffTouchesNothing(t *testing.T) {
	f := newFake(t, Options{})
	f.installUtena(t)

	if err := f.app.Sync(nil); err != nil {
		t.Fatalf("Sync: %v", err)
	}

	if len(f.fake.calls) != 0 {
		t.Errorf("launchctl calls = %v, want none", f.fake.calls)
	}
	if _, err := os.Stat(f.plistPath(serverLabel)); !os.IsNotExist(err) {
		t.Errorf("plist written with the option off: %v", err)
	}
}

func TestSyncFirstWritesAndBootstrapsTheServer(t *testing.T) {
	f := newFake(t, Options{RecordService: true})
	f.installUtena(t)

	if err := f.app.Sync(nil); err != nil {
		t.Fatalf("Sync: %v", err)
	}

	want := []string{"bootout sh.shizuku.utena-server", "bootstrap sh.shizuku.utena-server.plist"}
	if got := f.fake.mutating(); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("calls = %v, want %v", got, want)
	}
	if _, err := os.Stat(f.plistPath(serverLabel)); err != nil {
		t.Errorf("plist: %v", err)
	}
	entries, err := os.ReadDir(filepath.Join(f.home, "Library", "LaunchAgents"))
	if err != nil || len(entries) != 1 {
		t.Errorf("LaunchAgents = %v, %v; want only the server plist", entries, err)
	}
}

func TestSyncSecondTimeDoesNothing(t *testing.T) {
	f := newFake(t, Options{RecordService: true})
	f.installUtena(t)
	if err := f.app.Sync(nil); err != nil {
		t.Fatalf("Sync: %v", err)
	}
	f.fake.calls = nil

	if err := f.app.Sync(nil); err != nil {
		t.Fatalf("Sync: %v", err)
	}

	if got := f.fake.mutating(); len(got) != 0 {
		t.Errorf("second sync did %v, want nothing", got)
	}
}

func TestSyncChangedPlistIsReloaded(t *testing.T) {
	f := newFake(t, Options{RecordService: true})
	f.installUtena(t)
	if err := f.app.Sync(nil); err != nil {
		t.Fatalf("Sync: %v", err)
	}
	f.fake.calls = nil
	if err := os.WriteFile(f.plistPath(serverLabel), []byte("stale"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := f.app.Sync(nil); err != nil {
		t.Fatalf("Sync: %v", err)
	}

	want := "bootout sh.shizuku.utena-server|bootstrap sh.shizuku.utena-server.plist"
	if got := strings.Join(f.fake.mutating(), "|"); got != want {
		t.Errorf("calls = %s, want %s", got, want)
	}
	data, err := os.ReadFile(f.plistPath(serverLabel))
	if err != nil || string(data) != string(mustMarshal(t, serverAgent(f.home))) {
		t.Errorf("plist not rewritten: %v %s", err, data)
	}
}

func TestSyncUnloadedAgentIsBootstrappedAgain(t *testing.T) {
	f := newFake(t, Options{RecordService: true})
	f.installUtena(t)
	if err := f.app.Sync(nil); err != nil {
		t.Fatalf("Sync: %v", err)
	}
	delete(f.fake.loadedLabels, serverLabel)
	f.fake.calls = nil

	if err := f.app.Sync(nil); err != nil {
		t.Fatalf("Sync: %v", err)
	}

	want := "bootout sh.shizuku.utena-server|bootstrap sh.shizuku.utena-server.plist"
	if got := strings.Join(f.fake.mutating(), "|"); got != want {
		t.Errorf("calls = %s, want %s", got, want)
	}
}

func TestSyncMissingUtenaWarnsAndGoesOn(t *testing.T) {
	f := newFake(t, Options{RecordService: true})

	if err := f.app.Sync(nil); err != nil {
		t.Fatalf("Sync: %v", err)
	}

	if _, err := os.Stat(f.plistPath(serverLabel)); !os.IsNotExist(err) {
		t.Errorf("server plist written without utena: %v", err)
	}
	if len(f.fake.calls) != 0 {
		t.Errorf("launchctl calls = %v, want none", f.fake.calls)
	}
}

func TestSyncFailingBootstrapIsAnError(t *testing.T) {
	f := newFake(t, Options{RecordService: true})
	f.installUtena(t)
	f.fake.bootstrapErr = errors.New("boom")

	err := f.app.Sync(nil)

	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("Sync error = %v, want boom", err)
	}
	attempts := 0
	for _, c := range f.fake.calls {
		if strings.HasPrefix(c, "bootstrap ") {
			attempts++
		}
	}
	if attempts != bootstrapAttempts {
		t.Errorf("bootstrap attempts = %d, want %d", attempts, bootstrapAttempts)
	}
}

func TestRestartServer(t *testing.T) {
	cases := map[string]struct {
		opts       Options
		loaded     bool
		wantKicked bool
	}{
		"loaded":     {Options{RecordService: true}, true, true},
		"not loaded": {Options{RecordService: true}, false, false},
		"option off": {Options{}, true, false},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			f := newFake(t, tc.opts)
			f.fake.loadedLabels[serverLabel] = tc.loaded

			if err := f.app.restartServer(); err != nil {
				t.Fatalf("restartServer: %v", err)
			}

			want := []string{}
			if tc.wantKicked {
				want = []string{"kickstart " + serverLabel}
			}
			if got := f.fake.mutating(); strings.Join(got, "|") != strings.Join(want, "|") {
				t.Errorf("calls = %v, want %v", got, want)
			}
		})
	}
}

func TestNothingRefersToPostgresBeyondTheURL(t *testing.T) {
	plist := strings.ReplaceAll(string(mustMarshal(t, serverAgent("/Users/me"))), databaseURL, "")
	for _, file := range []string{"record.go", "utena.go"} {
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		src2 := strings.ReplaceAll(string(src), "postgres://utena@localhost:5433/utena?sslmode=disable", "")
		for _, bad := range []string{"postgres", "5433", "record/pg", "initdb", "createdb"} {
			if strings.Contains(strings.ToLower(src2), bad) {
				t.Errorf("%s refers to %q", file, bad)
			}
		}
	}
	for _, bad := range []string{"postgres", "5433", "record/pg"} {
		if strings.Contains(strings.ToLower(plist), bad) {
			t.Errorf("plist refers to %q", bad)
		}
	}
}
