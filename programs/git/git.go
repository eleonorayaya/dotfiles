package git

import (
	"embed"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/eleonorayaya/shizuku/app"
	"github.com/eleonorayaya/shizuku/pkg"
	"github.com/eleonorayaya/shizuku/util"
	"gopkg.in/ini.v1"
)

//go:embed all:contents
var contents embed.FS

const gitCompletionInit = `fpath=(~/.zsh $fpath)

autoload -Uz compinit && compinit`

var desiredGitConfigs = map[string]string{
	"core.excludesfile":    "~/.gitignore_global",
	"push.autoSetupRemote": "true",
}

type Identity struct {
	Name           string
	Email          string
	RemotePatterns []string
}

type Options struct {
	Identities []Identity
}

type App struct {
	opts Options
}

func New(opts Options) *App {
	return &App{opts: opts}
}

func identityFileName(id Identity) string {
	return ".config/git/identity-" + id.Name + ".gitconfig"
}

func (a *App) Name() string {
	return "git"
}

var ghExtensions = []string{
	"dlvhdr/gh-dash",
	"github/gh-stack",
}

func (a *App) Install(ctx *app.Context) error {
	if err := pkg.Install(pkg.Spec{Brew: "git", Apt: "git", Bin: "git"}); err != nil {
		return fmt.Errorf("failed to install git: %w", err)
	}

	if !util.BinaryExists("gh") {
		slog.Info("gh not found in PATH, skipping gh extensions")
		return nil
	}

	for _, repo := range ghExtensions {
		if ghExtensionInstalled(repo) {
			continue
		}

		cmd := exec.Command("gh", "extension", "install", repo)
		if output, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("failed to install %s extension: %s: %w", repo, string(output), err)
		}
	}

	// ponytail: gh skill install is idempotent and unguarded; add a check if it ever gets slow
	cmd := exec.Command("gh", "skill", "install", "github/gh-stack", "--agent", "claude-code", "--scope", "user")
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("failed to install gh-stack skill: %s: %w", string(output), err)
	}

	return nil
}

func ghExtensionInstalled(repo string) bool {
	cmd := exec.Command("gh", "extension", "list")
	output, err := cmd.Output()
	if err != nil {
		return false
	}

	return strings.Contains(string(output), repo)
}

func (a *App) AgentConfig() app.AgentConfig {
	return app.AgentConfig{
		SafeBashCommands: []string{
			"git diff",
			"git diff --stat",
			"git diff --cached",
			"git diff --cached --stat",
			"git diff --name-only",
			"git show:*",
			"gh pr diff:*",
			"gh pr status:*",
			"gh issue view:*",
			"gh issue list:*",
			"gh repo view:*",
			"git --version:*",
			"git status:*",
			"git log:*",
			"gh pr view:*",
			"gh pr list:*",
			"gh pr checks:*",
			"gh run view:*",
			"gh run list:*",
		},
		AllowedBashCommands: []string{
			"git diff:*",
			"git stash:*",
			"git grep:*",
			"git ls-remote:*",
			"gh run watch:*",
		},
		SandboxExcludedCommands: []string{
			"git add *",
			"git commit *",
			"git fetch *",
			"git pull *",
			"git push *",
			"git ls-remote *",
		},
		SandboxAllowedDomains: []string{
			"api.github.com",
			"cafe.github.com",
			"docs.github.com",
			"github.com",
			"raw.githubusercontent.com",
		},
		SandboxAllowWrite: []string{
			"~/.config/gh",
			"~/.cache/gh",
			"~/.local/share/gh",
			"~/.local/state/gh",
		},
	}
}

func (a *App) Generate(ctx *app.Context) (*app.GenerateResult, error) {
	fileMap, err := app.GenerateAppFiles("git", contents, nil, ctx.OutDir)
	if err != nil {
		return nil, fmt.Errorf("failed to generate app files: %w", err)
	}

	mergedPath, err := mergeGitConfig(ctx.OutDir, a.opts.Identities)
	if err != nil {
		return nil, fmt.Errorf("failed to merge gitconfig: %w", err)
	}
	fileMap[".gitconfig"] = mergedPath

	for _, id := range a.opts.Identities {
		idPath := filepath.Join(ctx.OutDir, "git", identityFileName(id))
		if err := util.EnsureDirExists(filepath.Dir(idPath)); err != nil {
			return nil, fmt.Errorf("failed to create identity dir: %w", err)
		}
		if err := os.WriteFile(idPath, []byte("[user]\n\temail = "+id.Email+"\n"), 0o644); err != nil {
			return nil, fmt.Errorf("failed to write %s identity: %w", id.Name, err)
		}
		fileMap[identityFileName(id)] = idPath
	}

	return &app.GenerateResult{
		FileMap: fileMap,
		DestDir: "~/",
	}, nil
}

func (a *App) Sync(ctx *app.Context) error {
	result, err := a.Generate(ctx)
	if err != nil {
		return err
	}

	if err := app.SyncAppFiles(result.FileMap, result.DestDir); err != nil {
		return fmt.Errorf("failed to sync app files: %w", err)
	}

	return nil
}

func mergeGitConfig(outDir string, identities []Identity) (string, error) {
	gitConfigPath, err := util.NormalizeFilePath("~/.gitconfig")
	if err != nil {
		return "", fmt.Errorf("failed to normalize gitconfig path: %w", err)
	}

	cfg, err := ini.LooseLoad(gitConfigPath)
	if err != nil {
		return "", fmt.Errorf("failed to load gitconfig: %w", err)
	}

	for key, value := range desiredGitConfigs {
		lastDot := strings.LastIndex(key, ".")
		section := key[:lastDot]
		keyName := key[lastDot+1:]
		cfg.Section(section).Key(keyName).SetValue(value)
	}

	for _, id := range identities {
		for _, pattern := range id.RemotePatterns {
			section := `includeIf "hasconfig:remote.*.url:` + pattern + `"`
			cfg.Section(section).Key("path").SetValue("~/" + identityFileName(id))
		}
	}

	outPath := filepath.Join(outDir, "git", ".gitconfig")
	if err := cfg.SaveTo(outPath); err != nil {
		return "", fmt.Errorf("failed to write merged gitconfig: %w", err)
	}

	return outPath, nil
}

func (a *App) Env() (*app.EnvSetup, error) {
	return &app.EnvSetup{
		InitScripts: []string{gitCompletionInit},
		Aliases: []app.Alias{
			{Name: "gsu", Command: "git status -uno"},
			{Name: "gittouch", Command: "git pull --rebase && git commit -m 'touch' --allow-empty && git push"},
		},
	}, nil
}
