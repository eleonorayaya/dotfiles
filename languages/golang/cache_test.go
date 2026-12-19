package golang

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func fill(t *testing.T, n int) string {
	t.Helper()
	dir := t.TempDir()
	sub := filepath.Join(dir, "ab")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, "entry"), make([]byte, n), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestTrimCache(t *testing.T) {
	cases := []struct {
		name      string
		size      int
		limit     int64
		wantClean bool
	}{
		{"under", 99, 100, false},
		{"at the limit", 100, 100, false},
		{"over", 101, 100, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := fill(t, tc.size)
			cleaned := false
			if err := trimCache("test cache", dir, tc.limit, func() error { cleaned = true; return nil }); err != nil {
				t.Fatal(err)
			}
			if cleaned != tc.wantClean {
				t.Errorf("cleaned = %v, want %v", cleaned, tc.wantClean)
			}
		})
	}
}

func TestTrimCacheMissingDir(t *testing.T) {
	err := trimCache("test cache", filepath.Join(t.TempDir(), "none"), 1, func() error { t.Error("cleaned"); return nil })
	if err == nil {
		t.Error("want an error for a missing cache dir")
	}
}

func TestLimits(t *testing.T) {
	if cacheLimitBytes != 20<<30 || lintCacheLimitBytes != 5<<30 || tempDirMaxAge != 24*time.Hour || tempDirPattern != "go-build*" {
		t.Errorf("limits changed: %d %d %s %s", cacheLimitBytes, lintCacheLimitBytes, tempDirMaxAge, tempDirPattern)
	}
}

func TestTrimTempDirs(t *testing.T) {
	tmp := t.TempDir()
	now := time.Now()
	mk := func(name string, age time.Duration, dir bool) string {
		p := filepath.Join(tmp, name)
		if dir {
			if err := os.MkdirAll(filepath.Join(p, "sub"), 0o755); err != nil {
				t.Fatal(err)
			}
		} else if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, now.Add(-age), now.Add(-age)); err != nil {
			t.Fatal(err)
		}
		return p
	}
	old := mk("go-build123", 48*time.Hour, true)
	mk("go-build-fresh", time.Hour, true)
	mk("go-build-edge", tempDirMaxAge, true)
	mk("go-build-file", 48*time.Hour, false)
	mk("other-old", 48*time.Hour, true)

	var removed []string
	if err := trimTempDirs(tmp, tempDirMaxAge, now, func(p string) error { removed = append(removed, p); return nil }); err != nil {
		t.Fatal(err)
	}
	if len(removed) != 1 || removed[0] != old {
		t.Errorf("removed = %v, want only %s", removed, old)
	}
	if _, err := os.Stat(old); err != nil {
		t.Errorf("the fake remove must not delete: %v", err)
	}
}
