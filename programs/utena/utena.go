package utena

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/eleonorayaya/shizuku/app"
	"github.com/eleonorayaya/shizuku/util"
)

//go:embed all:contents
var contents embed.FS

const (
	repoURL  = "https://github.com/eleonorayaya/utena"
	branch   = "next"
	cloneDir = ".local/src/utena"

	// completionInit loads utena's zsh completion. It runs after compinit,
	// which the git app sets up, because the script calls compdef.
	completionInit = `if command -v utena >/dev/null 2>&1; then source <(utena completion zsh); fi`
)

const (
	serverLabel = "sh.shizuku.utena-server"
	destDir     = "~/Library/"
	plistFile   = "LaunchAgents/" + serverLabel + ".plist"
	configFile  = "Application Support/utena/config.json"
	loadedCopy  = "~/.config/shizuku/utena-server.loaded.plist"
)

type Options struct {
	ServerURL string
	SQLite    string
}

type App struct {
	options Options
}

func New(opts Options) *App {
	return &App{options: opts}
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

	return a.startServer()
}

func (a *App) startServer() error {
	if a.options.SQLite == "" {
		return nil
	}

	plistPath := "~/Library/" + plistFile
	plist, err := util.ReadFileIfExists(plistPath)
	if err != nil {
		return err
	}
	if plist == nil {
		slog.Info("the utena server plist is not generated yet, run sync and then install again")
		return nil
	}

	target := "gui/" + strconv.Itoa(os.Getuid()) + "/" + serverLabel
	domain := "gui/" + strconv.Itoa(os.Getuid())
	if util.Run("", "launchctl", "print", target) != nil {
		return loadServer(domain, plistPath)
	}

	loaded, err := util.ReadFileIfExists(loadedCopy)
	if err != nil {
		return err
	}
	if bytes.Equal(plist, loaded) {
		if err := util.Run("", "launchctl", "kickstart", "-k", target); err != nil {
			return fmt.Errorf("failed to restart the utena server: %w", err)
		}
		return nil
	}

	if err := util.Run("", "launchctl", "bootout", target); err != nil {
		return fmt.Errorf("failed to unload the utena server: %w", err)
	}
	return loadServer(domain, plistPath)
}

func loadServer(domain, plistPath string) error {
	normalized, err := util.NormalizeFilePath(plistPath)
	if err != nil {
		return err
	}
	if err := util.Run("", "launchctl", "bootstrap", domain, normalized); err != nil {
		return fmt.Errorf("failed to load the utena server (run install again): %w", err)
	}

	copyPath, err := util.NormalizeFilePath(loadedCopy)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(copyPath), 0o755); err != nil {
		return fmt.Errorf("failed to create %s: %w", filepath.Dir(copyPath), err)
	}
	return util.CopyFile(normalized, copyPath)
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

func (a *App) Generate(ctx *app.Context) (*app.GenerateResult, error) {
	result := &app.GenerateResult{FileMap: map[string]string{}, DestDir: destDir}

	if a.options.SQLite != "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, fmt.Errorf("failed to find home dir: %w", err)
		}
		sqlite, err := util.NormalizeFilePath(a.options.SQLite)
		if err != nil {
			return nil, err
		}
		data := map[string]any{
			"Label":  serverLabel,
			"Binary": filepath.Join(home, "go", "bin", "utena"),
			"SQLite": sqlite,
			"Log":    filepath.Join(home, "Library", "Logs", "utena-server.log"),
		}
		fileMap, err := app.GenerateAppFiles("utena", contents, data, ctx.OutDir)
		if err != nil {
			return nil, fmt.Errorf("failed to generate app files: %w", err)
		}
		result.FileMap = fileMap
	}

	if a.options.ServerURL != "" {
		path, err := a.generateClientConfig(filepath.Join(ctx.OutDir, "utena"))
		if err != nil {
			return nil, err
		}
		result.FileMap[configFile] = path
	}

	return result, nil
}

func (a *App) generateClientConfig(appOutDir string) (string, error) {
	cfg, err := util.ReadJSONMap(destDir + configFile)
	if err != nil {
		return "", fmt.Errorf("failed to read the utena config: %w", err)
	}

	client := map[string]any{}
	if existing, found := cfg["client"]; found {
		m, ok := existing.(map[string]any)
		if !ok {
			return "", fmt.Errorf("failed to update the utena config: client is not an object")
		}
		client = m
	}
	client["server"] = a.options.ServerURL
	cfg["client"] = client

	path := filepath.Join(appOutDir, configFile)
	if err := util.WriteJSONMap(path, cfg); err != nil {
		return "", fmt.Errorf("failed to write the utena config: %w", err)
	}
	return path, nil
}

func (a *App) Sync(ctx *app.Context) error {
	if err := removeOrphans(); err != nil {
		return fmt.Errorf("failed to remove the old utena config: %w", err)
	}

	if err := removeGitHook(); err != nil {
		return fmt.Errorf("failed to remove the old utena git hook: %w", err)
	}

	result, err := a.Generate(ctx)
	if err != nil {
		return err
	}

	if err := app.SyncAppFiles(result.FileMap, result.DestDir); err != nil {
		return fmt.Errorf("failed to sync app files: %w", err)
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
