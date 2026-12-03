package utena

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestServerPlistWithSQLite(t *testing.T) {
	job := serverAgentFor("/Users/me", "sqlite:")
	got, err := job.Marshal()
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	compareGolden(t, "utena-server-sqlite.plist", got)
}

func TestRecordURL(t *testing.T) {
	cases := map[string]struct {
		opts Options
		want string
	}{
		"empty keeps the default": {Options{RecordService: true}, databaseURL},
		"sqlite":                  {Options{RecordService: true, DatabaseURL: "sqlite:"}, "sqlite:"},
		"absolute sqlite path":    {Options{DatabaseURL: "sqlite:///var/utena/record.db"}, "sqlite:///var/utena/record.db"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if got := tc.opts.recordURL(); got != tc.want {
				t.Errorf("recordURL = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestSyncWithoutDatabaseURLWritesTheDefaultGolden(t *testing.T) {
	f := newFake(t, Options{RecordService: true})
	f.installUtena(t)

	if err := f.app.Sync(nil); err != nil {
		t.Fatalf("Sync: %v", err)
	}

	data, err := os.ReadFile(f.plistPath(serverLabel))
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(filepath.Join("testdata", "utena-server.plist"))
	if err != nil {
		t.Fatal(err)
	}
	wantHome := strings.ReplaceAll(string(want), "/Users/me", f.home)
	if string(data) != wantHome {
		t.Errorf("plist differs from the default golden\ngot:\n%s\nwant:\n%s", data, wantHome)
	}
}

func TestSyncWithSQLiteWritesAndBootstrapsOnce(t *testing.T) {
	f := newFake(t, Options{RecordService: true, DatabaseURL: "sqlite:"})
	f.installUtena(t)

	if err := f.app.Sync(nil); err != nil {
		t.Fatalf("Sync: %v", err)
	}

	data, err := os.ReadFile(f.plistPath(serverLabel))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "<string>sqlite:</string>") {
		t.Errorf("plist does not set sqlite:\n%s", data)
	}
	want := "bootout sh.shizuku.utena-server|bootstrap sh.shizuku.utena-server.plist"
	if got := strings.Join(f.fake.mutating(), "|"); got != want {
		t.Errorf("calls = %s, want %s", got, want)
	}

	f.fake.calls = nil
	if err := f.app.Sync(nil); err != nil {
		t.Fatalf("second Sync: %v", err)
	}
	if got := f.fake.mutating(); len(got) != 0 {
		t.Errorf("second sync did %v, want nothing", got)
	}
}

func TestSyncChangedDatabaseURLIsReloaded(t *testing.T) {
	f := newFake(t, Options{RecordService: true})
	f.installUtena(t)
	if err := f.app.Sync(nil); err != nil {
		t.Fatalf("Sync: %v", err)
	}
	f.fake.calls = nil
	f.app.options.DatabaseURL = "sqlite:"

	if err := f.app.Sync(nil); err != nil {
		t.Fatalf("Sync: %v", err)
	}

	want := "bootout sh.shizuku.utena-server|bootstrap sh.shizuku.utena-server.plist"
	if got := strings.Join(f.fake.mutating(), "|"); got != want {
		t.Errorf("calls = %s, want %s", got, want)
	}
	data, err := os.ReadFile(f.plistPath(serverLabel))
	if err != nil || !strings.Contains(string(data), "<string>sqlite:</string>") {
		t.Errorf("plist not rewritten: %v %s", err, data)
	}
}
