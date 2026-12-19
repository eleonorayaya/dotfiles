package golang

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const (
	cacheLimitBytes     int64 = 20 << 30
	lintCacheLimitBytes int64 = 5 << 30
	tempDirMaxAge             = 24 * time.Hour
	tempDirPattern            = "go-build*"
)

func gb(n int64) string {
	return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
}

func cacheSize(dir string) (int64, error) {
	var total int64
	err := filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		total += info.Size()
		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("failed to measure %s: %w", dir, err)
	}
	return total, nil
}

func trimCache(name, dir string, limit int64, clean func() error) error {
	size, err := cacheSize(dir)
	if err != nil {
		return err
	}
	if size <= limit {
		fmt.Printf("%s: %s, within the %s limit, nothing to delete\n", name, gb(size), gb(limit))
		return nil
	}
	fmt.Printf("%s: %s is over the %s limit, deleting %s (%s)\n", name, gb(size), gb(limit), dir, gb(size))
	if err := clean(); err != nil {
		return fmt.Errorf("failed to clean the %s: %w", name, err)
	}
	return nil
}

func trimTempDirs(tmp string, maxAge time.Duration, now time.Time, remove func(string) error) error {
	matches, err := filepath.Glob(filepath.Join(tmp, tempDirPattern))
	if err != nil {
		return fmt.Errorf("failed to list %s: %w", tmp, err)
	}
	var errs []error
	found := false
	for _, m := range matches {
		info, err := os.Lstat(m)
		if err != nil || !info.IsDir() || now.Sub(info.ModTime()) <= maxAge {
			continue
		}
		found = true
		size, err := cacheSize(m)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		fmt.Printf("go build temp dir: deleting %s (%s, unused for over %s)\n", m, gb(size), maxAge)
		if err := remove(m); err != nil {
			errs = append(errs, fmt.Errorf("failed to remove %s: %w", m, err))
		}
	}
	if !found {
		fmt.Printf("go build temp dirs: none in %s older than %s, nothing to delete\n", tmp, maxAge)
	}
	return errors.Join(errs...)
}

func goBuildCacheDir() (string, error) {
	out, err := exec.Command("go", "env", "GOCACHE").Output()
	if err != nil {
		return "", fmt.Errorf("failed to find GOCACHE: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}

func lintCacheDir() (string, error) {
	out, err := exec.Command("golangci-lint", "cache", "status").Output()
	if err != nil {
		return "", fmt.Errorf("failed to find the golangci-lint cache: %w", err)
	}
	for _, line := range strings.Split(string(out), "\n") {
		if dir, ok := strings.CutPrefix(strings.TrimSpace(line), "Dir:"); ok {
			return strings.TrimSpace(dir), nil
		}
	}
	return "", errors.New("golangci-lint cache status printed no Dir line")
}

func runClean(name string, args ...string) func() error {
	return func() error {
		if output, err := exec.Command(name, args...).CombinedOutput(); err != nil {
			return fmt.Errorf("%s %s: %s: %w", name, strings.Join(args, " "), output, err)
		}
		return nil
	}
}

func cleanGoCaches() error {
	var errs []error

	dir, err := goBuildCacheDir()
	if err == nil {
		err = trimCache("go build cache", dir, cacheLimitBytes, runClean("go", "clean", "-cache"))
	}
	errs = append(errs, err)

	if _, lookErr := exec.LookPath("golangci-lint"); lookErr == nil {
		dir, err := lintCacheDir()
		if err == nil {
			err = trimCache("golangci-lint cache", dir, lintCacheLimitBytes, runClean("golangci-lint", "cache", "clean"))
		}
		errs = append(errs, err)
	} else {
		fmt.Println("golangci-lint cache: golangci-lint is not installed, skipping")
	}

	errs = append(errs, trimTempDirs(os.TempDir(), tempDirMaxAge, time.Now(), os.RemoveAll))
	return errors.Join(errs...)
}
