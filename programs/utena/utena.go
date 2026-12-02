package utena

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/eleonorayaya/shizuku/app"
	"github.com/eleonorayaya/shizuku/util"
)

const (
	repoURL  = "https://github.com/eleonorayaya/utena"
	branch   = "next"
	cloneDir = ".local/src/utena"

	// completionInit loads utena's zsh completion. It runs after compinit,
	// which the git app sets up, because the script calls compdef.
	completionInit = `if command -v utena >/dev/null 2>&1; then source <(utena completion zsh); fi`
)

type Options struct {
	RecordService bool
}

type App struct {
	options    Options
	launchctl  launchctl
	lookPath   func(string) (string, error)
	retryDelay time.Duration
}

func New(opts Options) *App {
	return &App{
		options:    opts,
		launchctl:  realLaunchctl{},
		lookPath:   exec.LookPath,
		retryDelay: bootstrapRetryDelay,
	}
}

func (a *App) Name() string {
	return "utena"
}

func (a *App) Install(ctx *app.Context) error {
	if err := dropCloneOnOtherBranch("~/" + cloneDir); err != nil {
		return err
	}

	repoPath, err := util.CloneOrPull(repoURL, branch, "~/"+cloneDir)
	if err != nil {
		return fmt.Errorf("failed to update utena: %w", err)
	}

	taskCmd := exec.Command("task", "install")
	taskCmd.Dir = repoPath
	if output, err := taskCmd.CombinedOutput(); err != nil {
		return fmt.Errorf("failed to install utena: %s: %w", string(output), err)
	}

	return a.restartServer()
}

// dropCloneOnOtherBranch removes the build clone if it has another branch
// checked out, such as the old utena's main, so the next clone starts clean
// on branch. The clone holds no work of its own: it exists only to build from.
func dropCloneOnOtherBranch(dest string) error {
	repoPath, err := util.NormalizeFilePath(dest)
	if err != nil {
		return err
	}
	if _, err := os.Stat(repoPath); os.IsNotExist(err) {
		return nil
	}
	out, err := exec.Command("git", "-C", repoPath, "symbolic-ref", "--short", "HEAD").Output()
	if err == nil && strings.TrimSpace(string(out)) == branch {
		return nil
	}
	if err := os.RemoveAll(repoPath); err != nil {
		return fmt.Errorf("failed to remove old utena clone: %w", err)
	}
	return nil
}

func (a *App) Env() (*app.EnvSetup, error) {
	return &app.EnvSetup{PostInitScripts: []string{completionInit}}, nil
}

func (a *App) Sync(ctx *app.Context) error {
	if err := removeOrphans(); err != nil {
		return fmt.Errorf("failed to remove the old utena config: %w", err)
	}

	if err := removeGitHook(); err != nil {
		return fmt.Errorf("failed to remove the old utena git hook: %w", err)
	}

	if a.options.RecordService {
		return a.syncRecordService()
	}

	return nil
}

// removeGitHook clears the post-checkout hook the old utena installed in the
// global git config. The current utena has no hook command.
func removeGitHook() error {
	for _, key := range []string{"hook.utena.command", "hook.utena.event"} {
		cmd := exec.Command("git", "config", "--global", "--unset-all", key)
		output, err := cmd.CombinedOutput()
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && exitErr.ExitCode() == 5 {
			continue // the key isn't set
		}
		if err != nil {
			return fmt.Errorf("failed to unset %s: %s: %w", key, string(output), err)
		}
	}
	return nil
}

func removeOrphans() error {
	for _, name := range []string{"daemon.json", "theme.json"} {
		path, err := util.NormalizeFilePath("~/.config/utena/" + name)
		if err != nil {
			return fmt.Errorf("failed to resolve %s: %w", name, err)
		}
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("failed to remove orphaned %s: %w", path, err)
		}
	}
	return nil
}
