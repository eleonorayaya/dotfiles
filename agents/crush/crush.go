package crush

import (
	"embed"
	"fmt"
	"maps"

	"github.com/eleonorayaya/shizuku/app"
	"github.com/eleonorayaya/shizuku/pkg"
)

//go:embed all:contents
var contents embed.FS

type Options struct {
	Provider string
	BaseURL  string
	APIKey   string
	Large    string
	Small    string
}

type App struct {
	opts Options
}

func New(opts Options) *App {
	return &App{opts: opts}
}

func (a *App) Name() string {
	return "crush"
}

func (a *App) Install(ctx *app.Context) error {
	if err := pkg.Install(pkg.Spec{Brew: "charmbracelet/tap/crush", Bin: "crush"}); err != nil {
		return fmt.Errorf("failed to install crush: %w", err)
	}

	return nil
}

func (a *App) Generate(ctx *app.Context, agents app.AgentContext) (*app.GenerateResult, error) {
	data := map[string]any{
		"Provider": a.opts.Provider,
		"BaseURL":  a.opts.BaseURL,
		"APIKey":   a.opts.APIKey,
		"Large":    a.opts.Large,
		"Small":    a.opts.Small,
	}

	fileMap, err := app.GenerateAppFiles("crush", contents, data, ctx.OutDir)
	if err != nil {
		return nil, fmt.Errorf("failed to generate app files: %w", err)
	}

	if ctx.Styles.Theme.Name != "" {
		themeFiles, err := writeThemeFiles(ctx.OutDir, ctx.Styles.Theme)
		if err != nil {
			return nil, fmt.Errorf("failed to generate theme: %w", err)
		}
		maps.Copy(fileMap, themeFiles)
	}

	return &app.GenerateResult{
		FileMap: fileMap,
		DestDir: "~/.config/crush/",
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
