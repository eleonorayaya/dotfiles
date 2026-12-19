package golang

import (
	"fmt"
	"io/fs"
	"log/slog"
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

func trimCache(dir string, limit int64, clean func() error) error {
	size, err := cacheSize(dir)
	if err != nil {
		return err
	}
	if size <= limit {
		slog.Debug("go build cache is within its limit", "bytes", size, "limit", limit)
		return nil
	}
	slog.Info("go build cache is over its limit, cleaning it", "bytes", size, "limit", limit)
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
