package opencode

import (
	"cmp"
	"embed"
	"fmt"
	"log/slog"
	"regexp"
	"runtime"
	"slices"
	"strings"

	"github.com/eleonorayaya/shizuku/app"
	"github.com/eleonorayaya/shizuku/pkg"
	"github.com/eleonorayaya/shizuku/util"
)

//go:embed all:contents
var contents embed.FS

const (
	tap        = "anomalyco/tap"
	tapFormula = tap + "/opencode"
)

var (
	allowEntry     = regexp.MustCompile(`^[A-Za-z0-9._/= -]+(:\*)?$`)
	askEntry       = regexp.MustCompile(`^[A-Za-z0-9._/= -]+( \*)?$`)
	envPlaceholder = regexp.MustCompile(`^\{env:[A-Z][A-Z0-9_]*\}$`)
)

type Options struct {
	Provider           string
	BaseURL            string
	APIKey             string
	Large              string
	Small              string
	Context            int
	DeniedBashCommands []string
}

type App struct {
	opts Options
}

func New(opts Options) *App {
	return &App{opts: opts}
}

func (a *App) Name() string {
	return "opencode"
}

func (a *App) Install(ctx *app.Context) error {
	migrated, err := leaveTap()
	if err != nil {
		return fmt.Errorf("failed to move opencode off the anomalyco tap: %w", err)
	}
	if migrated {
		if _, err := pkg.Run("", nil, "brew", "install", "opencode"); err != nil {
			return fmt.Errorf("failed to install opencode from homebrew core: %w", err)
		}
		return nil
	}

	if err := pkg.Install(pkg.Spec{Brew: "opencode", Bin: "opencode"}); err != nil {
		return fmt.Errorf("failed to install opencode: %w", err)
	}

	return nil
}

func leaveTap() (bool, error) {
	if runtime.GOOS != "darwin" {
		return false, nil
	}

	out, err := pkg.Run("", nil, "brew", "list", "--formula", "--full-name")
	if err != nil {
		return false, fmt.Errorf("failed to list brew formulae: %w", err)
	}

	migrated := false
	remaining := false
	for _, name := range strings.Fields(string(out)) {
		switch {
		case name == tapFormula:
			if _, err := pkg.Run("", nil, "brew", "uninstall", tapFormula); err != nil {
				return false, fmt.Errorf("failed to uninstall %s: %w", tapFormula, err)
			}
			migrated = true
		case strings.HasPrefix(name, tap+"/"):
			remaining = true
		}
	}

	if remaining {
		return migrated, nil
	}
	tapped, err := pkg.Run("", nil, "brew", "tap")
	if err != nil {
		return false, fmt.Errorf("failed to list brew taps: %w", err)
	}
	if slices.Contains(strings.Fields(string(tapped)), tap) {
		if _, err := pkg.Run("", nil, "brew", "untap", tap); err != nil {
			slog.Warn("could not untap anomalyco/tap", "error", err)
		}
	}
	return migrated, nil
}

func (a *App) Generate(ctx *app.Context, agents app.AgentContext) (*app.GenerateResult, error) {
	if a.opts.Provider != "" {
		for _, option := range []struct{ name, value string }{{"BaseURL", a.opts.BaseURL}, {"APIKey", a.opts.APIKey}} {
			if !envPlaceholder.MatchString(option.value) {
				return nil, fmt.Errorf("opencode option %s must be an {env:NAME} placeholder", option.name)
			}
		}
	}

	allow, ask, deny, err := a.bashRules(agents)
	if err != nil {
		return nil, err
	}

	small := cmp.Or(a.opts.Small, a.opts.Large)
	data := map[string]any{
		"Provider": a.opts.Provider,
		"BaseURL":  a.opts.BaseURL,
		"APIKey":   a.opts.APIKey,
		"Large":    a.opts.Large,
		"Small":    small,
		"Models":   util.DedupeStrings([]string{a.opts.Large}, []string{small}),
		"Context":  a.opts.Context,
		"Allow":    allow,
		"Ask":      ask,
		"Deny":     deny,
	}
	fileMap, err := app.GenerateAppFiles("opencode", contents, data, ctx.OutDir)
	if err != nil {
		return nil, fmt.Errorf("failed to generate app files: %w", err)
	}

	return &app.GenerateResult{
		FileMap: fileMap,
		DestDir: "~/.config/opencode/",
	}, nil
}

func (a *App) Sync(ctx *app.Context, agents app.AgentContext) error {
	result, err := a.Generate(ctx, agents)
	if err != nil {
		return err
	}

	if err := app.SyncAppFiles(result.FileMap, result.DestDir); err != nil {
		return fmt.Errorf("failed to sync app files: %w", err)
	}

	return nil
}

func (a *App) bashRules(agents app.AgentContext) (allow, ask, deny []string, err error) {
	var allowSources, askSources [][]string
	for _, ac := range agents.AgentConfigs {
		allowSources = append(allowSources, ac.SafeBashCommands)
		askSources = append(askSources, ac.SandboxExcludedCommands)
	}

	for _, entry := range util.DedupeStrings(allowSources...) {
		if !allowEntry.MatchString(entry) {
			slog.Warn("skipping an allowed bash command opencode can't express", "entry", entry)
			continue
		}
		allow = append(allow, pattern(entry))
	}
	for _, entry := range util.DedupeStrings(askSources...) {
		if !askEntry.MatchString(entry) {
			return nil, nil, nil, fmt.Errorf("bash command %q to ask for is not a plain command or a command followed by *", entry)
		}
		ask = append(ask, entry)
	}
	for _, entry := range util.DedupeStrings(a.opts.DeniedBashCommands) {
		if !allowEntry.MatchString(entry) {
			return nil, nil, nil, fmt.Errorf("denied bash command %q is not a plain command or a command followed by :*", entry)
		}
		deny = append(deny, pattern(entry))
	}

	allow = slices.DeleteFunc(util.DedupeStrings(allow), func(p string) bool {
		return slices.Contains(deny, p)
	})
	ask = slices.DeleteFunc(ask, func(p string) bool {
		return slices.Contains(allow, p) || slices.Contains(deny, p)
	})
	return allow, ask, util.DedupeStrings(deny), nil
}

func pattern(entry string) string {
	if prefix, ok := strings.CutSuffix(entry, ":*"); ok {
		return prefix + " *"
	}
	return entry
}
