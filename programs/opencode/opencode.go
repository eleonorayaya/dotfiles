package opencode

import (
	"embed"
	"fmt"

	"github.com/eleonorayaya/shizuku/app"
	"github.com/eleonorayaya/shizuku/pkg"
)

//go:embed all:contents
var contents embed.FS

type Options struct {
	Provider   string
	BaseURLEnv string
	APIKeyEnv  string
	Model      string
	Context    int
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

func (a *App) Generate(ctx *app.Context) (*app.GenerateResult, error) {
	data := map[string]any{
		"Provider":   a.opts.Provider,
		"BaseURLEnv": a.opts.BaseURLEnv,
		"APIKeyEnv":  a.opts.APIKeyEnv,
		"Model":      a.opts.Model,
		"Context":    a.opts.Context,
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
