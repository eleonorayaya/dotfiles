package utena

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/eleonorayaya/shizuku/util"
	"github.com/eleonorayaya/shizuku/util/launchd"
)

const (
	serverLabel  = "sh.shizuku.utena-server"
	serverListen = "127.0.0.1:7400"
	databaseURL  = "postgres://utena@localhost:5433/utena?sslmode=disable"

	bootstrapAttempts   = 20
	bootstrapRetryDelay = 250 * time.Millisecond
)

type launchctl interface {
	loaded(label string) bool
	bootout(label string)
	bootstrap(plistPath string) error
	kickstart(label string) error
}

type realLaunchctl struct{}

func (realLaunchctl) domain() string {
	return "gui/" + strconv.Itoa(os.Getuid())
}

func (r realLaunchctl) loaded(label string) bool {
	return exec.Command("launchctl", "print", r.domain()+"/"+label).Run() == nil
}

func (r realLaunchctl) bootout(label string) {
	exec.Command("launchctl", "bootout", r.domain()+"/"+label).Run()
}

func (r realLaunchctl) bootstrap(plistPath string) error {
	out, err := exec.Command("launchctl", "bootstrap", r.domain(), plistPath).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func (r realLaunchctl) kickstart(label string) error {
	out, err := exec.Command("launchctl", "kickstart", "-k", r.domain()+"/"+label).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func utenaBinary(home string) string {
	return filepath.Join(home, "go", "bin", "utena")
}

func serverAgent(home string) launchd.Job {
	return serverAgentFor(home, databaseURL)
}

func (o Options) recordURL() string {
	if o.DatabaseURL == "" {
		return databaseURL
	}
	return o.DatabaseURL
}

func serverAgentFor(home, url string) launchd.Job {
	return launchd.Job{
		Label:                serverLabel,
		ProgramArguments:     []string{utenaBinary(home), "server", "--listen", serverListen},
		EnvironmentVariables: map[string]string{"UTENA_DATABASE_URL": url},
		RunAtLoad:            true,
		KeepAlive:            true,
		StandardOutPath:      filepath.Join(home, "Library", "Logs", "utena-record-server.log"),
		StandardErrorPath:    filepath.Join(home, "Library", "Logs", "utena-record-server.log"),
	}
}

func (a *App) syncRecordService() error {
	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("failed to find home dir: %w", err)
	}
	if err := util.EnsureDirExists(filepath.Join(home, "Library", "LaunchAgents")); err != nil {
		return err
	}
	if err := util.EnsureDirExists(filepath.Join(home, "Library", "Logs")); err != nil {
		return err
	}

	if _, err := os.Stat(utenaBinary(home)); err != nil {
		slog.Warn("utena is not installed, skipping the utena record server agent", "path", utenaBinary(home))
		return nil
	}
	return a.syncAgent(home, serverAgentFor(home, a.options.recordURL()))
}

func (a *App) syncAgent(home string, ag launchd.Job) error {
	plist, err := ag.Marshal()
	if err != nil {
		return fmt.Errorf("failed to build %s plist: %w", ag.Label, err)
	}
	plistPath := filepath.Join(home, "Library", "LaunchAgents", ag.Label+".plist")
	if current, err := os.ReadFile(plistPath); err == nil && bytes.Equal(current, plist) && a.launchctl.loaded(ag.Label) {
		return nil
	} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("failed to read %s: %w", plistPath, err)
	}
	if err := os.WriteFile(plistPath, plist, 0o644); err != nil {
		return fmt.Errorf("failed to write %s: %w", plistPath, err)
	}

	a.launchctl.bootout(ag.Label)
	var lastErr error
	for range bootstrapAttempts {
		err := a.launchctl.bootstrap(plistPath)
		if err == nil {
			return nil
		}
		lastErr = err
		time.Sleep(a.retryDelay)
	}
	return fmt.Errorf("failed to start %s: %w", ag.Label, lastErr)
}

func (a *App) restartServer() error {
	if !a.options.RecordService || !a.launchctl.loaded(serverLabel) {
		return nil
	}
	if err := a.launchctl.kickstart(serverLabel); err != nil {
		return fmt.Errorf("failed to restart %s: %w", serverLabel, err)
	}
	return nil
}
