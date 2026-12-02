package utena

import (
	"embed"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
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

type Options struct {
	Browser    string
	Follower   bool
	Bundles    map[string]app.Bundle
	McpServers map[string]map[string]any
}

type App struct {
	opts Options
}

func New(opts Options) *App {
	return &App{opts: opts}
}

func (a *App) Name() string {
	return "utena"
}

func (a *App) Install(ctx *app.Context) error {
	if a.opts.Follower {
		return nil
	}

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

	return nil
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
	colors := ctx.Styles.Theme.Colors
	data := map[string]any{
		"Primary":               colors.Primary,
		"PrimaryVariant":        colors.PrimaryVariant,
		"Secondary":             colors.Secondary,
		"Tertiary":              colors.Tertiary,
		"SurfaceVariant":        colors.SurfaceVariant,
		"SurfaceHighlight":      colors.SurfaceHighlight,
		"Selection":             colors.Selection,
		"TextOnSurface":         colors.TextOnSurface,
		"TextOnSurfaceEmphasis": colors.TextOnSurfaceEmphasis,
		"TextOnSurfaceVariant":  colors.TextOnSurfaceVariant,
		"TextOnSurfaceMuted":    colors.TextOnSurfaceMuted,
		"TextOnPrimary":         colors.TextOnPrimary,
		"Blue":                  colors.Palette.Blue,
		"BrightMagenta":         colors.Palette.BrightMagenta,
		"Green":                 colors.Palette.Green,
		"BrightYellow":          colors.Palette.BrightYellow,
		"Path":                  colors.Path,
		"Error":                 colors.Error,
	}

	fileMap, err := app.GenerateAppFiles("utena", contents, data, ctx.OutDir)
	if err != nil {
		return nil, fmt.Errorf("failed to generate utena files: %w", err)
	}

	daemonPath := filepath.Join(ctx.OutDir, "utena", "daemon.json")
	if err := util.WriteJSON(daemonPath, a.daemonConfig()); err != nil {
		return nil, fmt.Errorf("failed to write daemon.json: %w", err)
	}
	fileMap["daemon.json"] = daemonPath

	return &app.GenerateResult{
		FileMap: fileMap,
		DestDir: "~/.config/utena/",
	}, nil
}

type daemonConfig struct {
	Browser    string                    `json:"browser,omitempty"`
	Bundles    map[string]app.Bundle     `json:"bundles,omitempty"`
	McpServers map[string]map[string]any `json:"mcp_servers,omitempty"`
}

func (a *App) daemonConfig() daemonConfig {
	return daemonConfig{
		Browser:    a.opts.Browser,
		Bundles:    a.opts.Bundles,
		McpServers: a.opts.McpServers,
	}
}

func (a *App) AgentConfig() app.AgentConfig {
	return app.AgentConfig{
		Bundles:    a.opts.Bundles,
		McpServers: a.opts.McpServers,
	}
}

func (a *App) Sync(ctx *app.Context) error {
	result, err := a.Generate(ctx)
	if err != nil {
		return err
	}

	if err := app.SyncAppFiles(result.FileMap, result.DestDir); err != nil {
		return fmt.Errorf("failed to sync utena files: %w", err)
	}

	if err := removeGitHook(); err != nil {
		return fmt.Errorf("failed to remove the old utena git hook: %w", err)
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
