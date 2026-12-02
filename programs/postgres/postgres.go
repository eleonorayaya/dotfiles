package postgres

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

	"github.com/eleonorayaya/shizuku/app"
	"github.com/eleonorayaya/shizuku/pkg"
	"github.com/eleonorayaya/shizuku/util"
	"github.com/eleonorayaya/shizuku/util/launchd"
)

const (
	label    = "sh.shizuku.utena-postgres"
	formula  = "postgresql@17"
	port     = 5433
	role     = "utena"
	database = "utena"
	locale   = "en_US.UTF-8"

	bootstrapAttempts   = 20
	bootstrapRetryDelay = 250 * time.Millisecond
)

type runFunc func(stdin, name string, args ...string) ([]byte, error)

type App struct {
	run        runFunc
	install    func(pkg.Spec) error
	upgrading  func() (bool, error)
	uid        int
	retryDelay time.Duration
}

func New() *App {
	return &App{
		run:        execRun,
		install:    pkg.Install,
		upgrading:  pkg.Upgrading,
		uid:        os.Getuid(),
		retryDelay: bootstrapRetryDelay,
	}
}

func (a *App) Name() string {
	return "postgres"
}

func execRun(stdin, name string, args ...string) ([]byte, error) {
	cmd := exec.Command(name, args...)
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return stdout.Bytes(), fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, strings.TrimSpace(stderr.String()+stdout.String()))
	}
	return stdout.Bytes(), nil
}

func dataDir(home string) string {
	return filepath.Join(home, "Library", "Application Support", "shizuku", "postgres", "17")
}

func logPath(home string) string {
	return filepath.Join(home, "Library", "Logs", "utena-postgres.log")
}

func postgresAgent(home, prefix string) launchd.Job {
	return launchd.Job{
		Label: label,
		ProgramArguments: []string{
			filepath.Join(prefix, "bin", "postgres"),
			"-D", dataDir(home),
			"-p", strconv.Itoa(port),
			"-c", "listen_addresses=localhost",
		},
		RunAtLoad:         true,
		KeepAlive:         true,
		StandardOutPath:   logPath(home),
		StandardErrorPath: logPath(home),
	}
}

func (a *App) domain() string {
	return "gui/" + strconv.Itoa(a.uid)
}

func (a *App) loaded() bool {
	_, err := a.run("", "launchctl", "print", a.domain()+"/"+label)
	return err == nil
}

func (a *App) Install(ctx *app.Context) error {
	if err := a.install(pkg.Spec{Brew: formula}); err != nil {
		return fmt.Errorf("failed to install %s: %w", formula, err)
	}

	upgrading, err := a.upgrading()
	if err != nil {
		return err
	}
	if !upgrading || !a.loaded() {
		return nil
	}
	if _, err := a.run("", "launchctl", "kickstart", "-k", a.domain()+"/"+label); err != nil {
		return fmt.Errorf("failed to restart %s: %w", label, err)
	}
	return nil
}

func (a *App) Sync(ctx *app.Context) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("failed to find home dir: %w", err)
	}

	prefix, err := a.prefix()
	if err != nil {
		return err
	}
	if prefix == "" {
		return nil
	}

	for _, dir := range []string{
		filepath.Dir(dataDir(home)),
		filepath.Join(home, "Library", "LaunchAgents"),
		filepath.Join(home, "Library", "Logs"),
	} {
		if err := util.EnsureDirExists(dir); err != nil {
			return err
		}
	}

	if err := a.initCluster(prefix, dataDir(home)); err != nil {
		return err
	}
	return a.syncAgent(home, postgresAgent(home, prefix))
}

func (a *App) prefix() (string, error) {
	out, err := a.run("", "brew", "--prefix", formula)
	if err != nil {
		return "", fmt.Errorf("failed to find %s: %w", formula, err)
	}
	prefix := strings.TrimSpace(string(out))
	binary := filepath.Join(prefix, "bin", "postgres")
	if _, err := os.Stat(binary); err != nil {
		slog.Warn("postgres is not installed, skipping the utena postgres agent", "path", binary)
		return "", nil
	}
	return prefix, nil
}

func (a *App) initCluster(prefix, dir string) error {
	if _, err := os.Stat(filepath.Join(dir, "PG_VERSION")); err == nil {
		return nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("failed to check %s: %w", dir, err)
	}

	tmp := dir + ".tmp"
	if err := os.RemoveAll(tmp); err != nil {
		return fmt.Errorf("failed to remove stale %s: %w", tmp, err)
	}

	if _, err := a.run("", filepath.Join(prefix, "bin", "initdb"),
		"-U", role, "--auth=trust", "-E", "UTF8", "--locale="+locale, "-D", tmp); err != nil {
		return fmt.Errorf("failed to initialize the postgres cluster: %w", err)
	}
	if _, err := a.run("CREATE DATABASE "+database+";\n", filepath.Join(prefix, "bin", "postgres"),
		"--single", "-c", "exit_on_error=on", "-D", tmp, "postgres"); err != nil {
		return fmt.Errorf("failed to create the %s database: %w", database, err)
	}
	if err := os.Rename(tmp, dir); err != nil {
		return fmt.Errorf("failed to move the postgres cluster into place: %w", err)
	}
	return nil
}

func (a *App) syncAgent(home string, job launchd.Job) error {
	plist, err := job.Marshal()
	if err != nil {
		return fmt.Errorf("failed to build %s plist: %w", job.Label, err)
	}
	plistPath := filepath.Join(home, "Library", "LaunchAgents", job.Label+".plist")
	if current, err := os.ReadFile(plistPath); err == nil && bytes.Equal(current, plist) && a.loaded() {
		return nil
	} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("failed to read %s: %w", plistPath, err)
	}
	if err := os.WriteFile(plistPath, plist, 0o644); err != nil {
		return fmt.Errorf("failed to write %s: %w", plistPath, err)
	}

	a.run("", "launchctl", "bootout", a.domain()+"/"+job.Label)
	var lastErr error
	for range bootstrapAttempts {
		_, err := a.run("", "launchctl", "bootstrap", a.domain(), plistPath)
		if err == nil {
			return nil
		}
		lastErr = err
		time.Sleep(a.retryDelay)
	}
	return fmt.Errorf("failed to start %s: %w", job.Label, lastErr)
}
