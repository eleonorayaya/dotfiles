package sketchybar

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/eleonorayaya/shizuku/programs/sketchybar/bar"
	"github.com/eleonorayaya/shizuku/util"
	"github.com/eleonorayaya/shizuku/util/launchd"
)

const (
	bottomLabel         = "sh.shizuku.bottombar"
	bootstrapAttempts   = 20
	bootstrapRetryDelay = 250 * time.Millisecond
)

func syncBottomBar() error {
	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("failed to find home dir: %w", err)
	}
	sketchybarPath, err := exec.LookPath("sketchybar")
	if err != nil {
		return fmt.Errorf("sketchybar not installed: %w", err)
	}

	link := filepath.Join(home, ".local", "bin", bar.BottomBinary)
	if err := util.EnsureDirExists(filepath.Dir(link)); err != nil {
		return err
	}
	if current, err := os.Readlink(link); err != nil || current != sketchybarPath {
		os.Remove(link)
		if err := os.Symlink(sketchybarPath, link); err != nil {
			return fmt.Errorf("failed to link %s: %w", link, err)
		}
	}

	plistPath := filepath.Join(home, "Library", "LaunchAgents", bottomLabel+".plist")
	if err := util.EnsureDirExists(filepath.Dir(plistPath)); err != nil {
		return err
	}
	plist, err := bottomPlist(home, link)
	if err != nil {
		return err
	}
	domain := "gui/" + strconv.Itoa(os.Getuid())
	if current, err := os.ReadFile(plistPath); err == nil && bytes.Equal(current, plist) && exec.Command("launchctl", "print", domain+"/"+bottomLabel).Run() == nil {
		if out, err := exec.Command(link, "--reload").CombinedOutput(); err != nil {
			return fmt.Errorf("failed to reload bottom bar: %w: %s", err, strings.TrimSpace(string(out)))
		}
		return nil
	}
	if err := os.WriteFile(plistPath, plist, 0o644); err != nil {
		return fmt.Errorf("failed to write %s: %w", plistPath, err)
	}

	exec.Command("launchctl", "bootout", domain+"/"+bottomLabel).Run()
	var lastErr error
	for range bootstrapAttempts {
		out, err := exec.Command("launchctl", "bootstrap", domain, plistPath).CombinedOutput()
		if err == nil {
			return nil
		}
		lastErr = fmt.Errorf("%w: %s", err, strings.TrimSpace(string(out)))
		time.Sleep(bootstrapRetryDelay)
	}
	return fmt.Errorf("failed to start bottom bar: %w", lastErr)
}

func bottomPlist(home, binary string) ([]byte, error) {
	path := strings.Join([]string{
		filepath.Join(home, ".local", "bin"),
		filepath.Join(home, "go", "bin"),
		"/opt/homebrew/bin", "/usr/local/bin", "/usr/bin", "/bin", "/usr/sbin", "/sbin",
	}, ":")
	logPath := filepath.Join(home, "Library", "Logs", "shizuku-bottombar.log")
	plist, err := launchd.Job{
		Label:                bottomLabel,
		ProgramArguments:     []string{binary, "--config", filepath.Join(home, ".config", "sketchybar", "bottombarrc")},
		EnvironmentVariables: map[string]string{"PATH": path},
		RunAtLoad:            true,
		KeepAlive:            true,
		ProcessType:          "Interactive",
		StandardOutPath:      logPath,
		StandardErrorPath:    logPath,
	}.Marshal()
	if err != nil {
		return nil, fmt.Errorf("failed to build bottom bar plist: %w", err)
	}
	return plist, nil
}
