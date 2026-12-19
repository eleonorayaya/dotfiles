package golang

import (
	"os"
	"path/filepath"
	"testing"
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
			if err := trimCache(dir, tc.limit, func() error { cleaned = true; return nil }); err != nil {
				t.Fatal(err)
			}
			if cleaned != tc.wantClean {
				t.Errorf("cleaned = %v, want %v", cleaned, tc.wantClean)
			}
		})
	}
}

func TestTrimCacheMissingDir(t *testing.T) {
	err := trimCache(filepath.Join(t.TempDir(), "none"), 1, func() error { t.Error("cleaned"); return nil })
	if err == nil {
		t.Error("want an error for a missing cache dir")
	}
}

func TestCacheLimit(t *testing.T) {
	if cacheLimitBytes != 20<<30 {
		t.Errorf("limit = %d", cacheLimitBytes)
	}
}
