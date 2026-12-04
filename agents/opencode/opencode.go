package opencode

import (
	"cmp"
	"embed"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"strings"

	"github.com/eleonorayaya/shizuku/app"
	"github.com/eleonorayaya/shizuku/pkg"
	"github.com/eleonorayaya/shizuku/util"
)

//go:embed all:contents
var contents embed.FS

var (
	allowEntry     = regexp.MustCompile(`^[A-Za-z0-9._/= -]+(:\*)?$`)
	askEntry       = regexp.MustCompile(`^[A-Za-z0-9._/= -]+( \*)?$`)
	envPlaceholder = regexp.MustCompile(`^\{env:[A-Z][A-Z0-9_]*\}$`)
)

type Options struct {
	Provider            string
	BaseURL             string
	APIKey              string
	Large               string
	Small               string
	Context             int
	AllowedBashCommands []string
	DeniedBashCommands  []string
	Exclude             []string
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
	if err := pkg.Install(pkg.Spec{Brew: "anomalyco/tap/opencode", Bin: "opencode"}); err != nil {
		return fmt.Errorf("failed to install opencode: %w", err)
	}

	return nil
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
	allowSources := [][]string{a.opts.AllowedBashCommands}
	var askSources [][]string
	for _, ac := range agents.AgentConfigs {
		allowSources = append(allowSources, ac.AllowedBashCommands)
		askSources = append(askSources, ac.SandboxExcludedCommands)
	}

	for _, entry := range util.DedupeStrings(allowSources...) {
		if slices.Contains(a.opts.Exclude, entry) {
			continue
		}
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
		return slices.Contains(ask, p) || slices.Contains(deny, p)
	})
	ask = slices.DeleteFunc(ask, func(p string) bool {
		return slices.Contains(deny, p)
	})
	return allow, ask, util.DedupeStrings(deny), nil
}

func pattern(entry string) string {
	if prefix, ok := strings.CutSuffix(entry, ":*"); ok {
		return prefix + " *"
	}
	return entry
}
