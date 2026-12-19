package golang

import (
	"fmt"
	"io/fs"
	"os/exec"
	"path/filepath"
	"strings"
)

const cacheLimitBytes int64 = 20 << 30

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

func gb(n int64) string {
	return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
}

func trimCache(dir string, limit int64, clean func() error) error {
	size, err := cacheSize(dir)
	if err != nil {
		return err
	}
	if size <= limit {
		fmt.Printf("go build cache: %s, within the %s limit, nothing to delete\n", gb(size), gb(limit))
		return nil
	}
	fmt.Printf("go build cache: %s is over the %s limit, deleting %s (%s)\n", gb(size), gb(limit), dir, gb(size))
	if err := clean(); err != nil {
		return fmt.Errorf("failed to clean the go build cache: %w", err)
	}
	return nil
}

func trimGoBuildCache() error {
	out, err := exec.Command("go", "env", "GOCACHE").Output()
	if err != nil {
		return fmt.Errorf("failed to find GOCACHE: %w", err)
	}
	return trimCache(strings.TrimSpace(string(out)), cacheLimitBytes, func() error {
		if output, err := exec.Command("go", "clean", "-cache").CombinedOutput(); err != nil {
			return fmt.Errorf("go clean -cache: %s: %w", output, err)
		}
		return nil
	})
}
