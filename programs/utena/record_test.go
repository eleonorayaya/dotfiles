package utena

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
	a.lookPath = func(string) (string, error) { return "/opt/homebrew/bin/postgres", nil }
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

func contains(t *testing.T, s string, wants ...string) {
	t.Helper()
	for _, w := range wants {
		if !strings.Contains(s, w) {
			t.Errorf("plist missing %q:\n%s", w, s)
		}
	}
}

func TestPostgresPlist(t *testing.T) {
	got := string(postgresAgent("/Users/me", "/opt/homebrew/bin/postgres").plist())
	contains(t, got,
		"<string>sh.shizuku.utena-postgres</string>",
		"<string>/opt/homebrew/bin/postgres</string>",
		"<string>-D</string>", "<string>/Users/me/utena/record/pg</string>",
		"<string>-p</string>", "<string>5433</string>",
		"<string>-h</string>", "<string>localhost</string>",
		"<string>-k</string>", "<string>/Users/me/utena/record</string>",
		"<key>KeepAlive</key>\n\t<true/>",
		"<key>RunAtLoad</key>\n\t<true/>",
		"<key>StandardOutPath</key>\n\t<string>/Users/me/Library/Logs/utena-record-postgres.log</string>",
		"<key>StandardErrorPath</key>\n\t<string>/Users/me/Library/Logs/utena-record-postgres.log</string>",
	)
	if strings.Contains(got, "EnvironmentVariables") || strings.Contains(got, "~") {
		t.Errorf("postgres plist has env or tilde:\n%s", got)
	}
}

func TestServerPlist(t *testing.T) {
	got := string(serverAgent("/Users/me").plist())
	contains(t, got,
		"<string>sh.shizuku.utena-server</string>",
		"<string>/Users/me/go/bin/utena</string>",
		"<string>server</string>", "<string>--listen</string>", "<string>127.0.0.1:7400</string>",
		"<key>UTENA_DATABASE_URL</key>",
		"<string>postgres://utena@localhost:5433/utena?sslmode=disable</string>",
		"<key>KeepAlive</key>\n\t<true/>",
		"<string>/Users/me/Library/Logs/utena-record-server.log</string>",
	)
	if strings.Contains(got, "<key>PATH</key>") {
		t.Errorf("server plist sets PATH:\n%s", got)
	}
}

func TestPlistEscapesXML(t *testing.T) {
	got := string(agent{
		label: "a&b",
		args:  []string{"/x/<y>", "--q=1&2"},
		env:   [][2]string{{"K", "postgres://h/d?a=1&b=2"}},
		log:   "/l/\"og\".log",
	}.plist())
	contains(t, got, "a&amp;b", "/x/&lt;y&gt;", "--q=1&amp;2", "a=1&amp;b=2")
	if strings.Contains(got, "1&2") || strings.Contains(got, "<y>") {
		t.Errorf("unescaped content:\n%s", got)
	}
}

func TestSyncOptionOffTouchesNothing(t *testing.T) {
	f := newFake(t, Options{})
	f.installUtena(t)
	f.app.lookPath = func(string) (string, error) {
		t.Error("lookPath called with the option off")
		return "", errors.New("unexpected")
	}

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

func TestSyncFirstWritesAndBootstrapsBoth(t *testing.T) {
	f := newFake(t, Options{RecordService: true})
	f.installUtena(t)

	if err := f.app.Sync(nil); err != nil {
		t.Fatalf("Sync: %v", err)
	}

	want := []string{
		"bootout sh.shizuku.utena-postgres", "bootstrap sh.shizuku.utena-postgres.plist",
		"bootout sh.shizuku.utena-server", "bootstrap sh.shizuku.utena-server.plist",
	}
	if got := f.fake.mutating(); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("calls = %v, want %v", got, want)
	}
	for _, label := range []string{postgresLabel, serverLabel} {
		if _, err := os.Stat(f.plistPath(label)); err != nil {
			t.Errorf("plist %s: %v", label, err)
		}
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
	f.app.lookPath = func(string) (string, error) { return "/usr/local/bin/postgres", nil }

	if err := f.app.Sync(nil); err != nil {
		t.Fatalf("Sync: %v", err)
	}

	want := "bootout sh.shizuku.utena-postgres|bootstrap sh.shizuku.utena-postgres.plist"
	if got := strings.Join(f.fake.mutating(), "|"); got != want {
		t.Errorf("calls = %s, want %s", got, want)
	}
	data, err := os.ReadFile(f.plistPath(postgresLabel))
	if err != nil || !strings.Contains(string(data), "/usr/local/bin/postgres") {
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

func TestSyncMissingPostgresWarnsAndGoesOn(t *testing.T) {
	f := newFake(t, Options{RecordService: true})
	f.installUtena(t)
	f.app.lookPath = func(string) (string, error) { return "", errors.New("not found") }

	if err := f.app.Sync(nil); err != nil {
		t.Fatalf("Sync: %v", err)
	}

	if _, err := os.Stat(f.plistPath(postgresLabel)); !os.IsNotExist(err) {
		t.Errorf("postgres plist written without postgres: %v", err)
	}
	if _, err := os.Stat(f.plistPath(serverLabel)); err != nil {
		t.Errorf("server plist: %v", err)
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
	if _, err := os.Stat(f.plistPath(postgresLabel)); err != nil {
		t.Errorf("postgres plist: %v", err)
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
