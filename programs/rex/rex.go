package rex

import (
	"embed"
	"encoding/json"
	"fmt"
	"log/slog"
	"path/filepath"

	"github.com/eleonorayaya/shizuku/app"
	"github.com/eleonorayaya/shizuku/pkg"
	"github.com/eleonorayaya/shizuku/util"
)

//go:embed all:contents
var contents embed.FS

//go:embed theme.tmpl
var themeTemplate embed.FS

const (
	destDir      = "~/.config/rex/"
	themeDir     = "themes/"
	settingsFile = "settings.lua"
)

type App struct{}

func New() *App {
	return &App{}
}

func (a *App) Name() string {
	return "rex"
}

func (a *App) Generate(ctx *app.Context) (*app.GenerateResult, error) {
	theme := ctx.Styles.Theme
	if theme.Type != "light" && theme.Type != "dark" {
		return nil, fmt.Errorf("theme %q has type %q; rex needs light or dark", theme.Name, theme.Type)
	}

	data := map[string]any{
		"Name":       theme.Name,
		"Type":       theme.Type,
		"Colors":     theme.Colors,
		"Background": ctx.Styles.TerminalBackground(),
	}

	fileMap, err := app.GenerateAppFiles("rex", contents, data, ctx.OutDir)
	if err != nil {
		return nil, fmt.Errorf("failed to generate app files: %w", err)
	}

	file := themeFile(theme.Name)
	outFile := filepath.Join(ctx.OutDir, "rex", file)
	if err := util.EnsureDirExists(filepath.Dir(outFile)); err != nil {
		return nil, fmt.Errorf("failed to create rex theme dir: %w", err)
	}
	if err := util.GenerateTemplateFromFS(themeTemplate, "theme.tmpl", data, outFile); err != nil {
		return nil, fmt.Errorf("failed to generate rex theme: %w", err)
	}
	fileMap[file] = outFile

	return &app.GenerateResult{
		FileMap: fileMap,
		DestDir: destDir,
	}, nil
}

func themeFile(name string) string {
	return themeDir + name
}

func (a *App) Sync(ctx *app.Context) error {
	result, err := a.Generate(ctx)
	if err != nil {
		return err
	}

	if err := app.SyncAppFiles(result.FileMap, result.DestDir); err != nil {
		return fmt.Errorf("failed to sync app files: %w", err)
	}

	if !util.BinaryExists("rex") {
		slog.Warn("rex is not on PATH; run 'rex config reload', import the theme and run 'rex do ~/.config/rex/settings.lua' yourself")
		return nil
	}

	if err := util.Run("", "rex", "config", "check"); err != nil {
		return fmt.Errorf("rex config check failed: %w", err)
	}

	if err := util.Run("", "rex", "config", "reload"); err != nil {
		slog.Warn("failed to reload rex config", "error", err)
	}

	dir, err := util.NormalizeFilePath(destDir)
	if err != nil {
		return fmt.Errorf("failed to resolve rex config dir: %w", err)
	}

	configureApps(filepath.Join(dir, themeFile(ctx.Styles.Theme.Name)), filepath.Join(dir, settingsFile))

	return nil
}

func configureApps(theme, settings string) {
	out, err := pkg.Run("", nil, "rex", "client", "ls", "--json")
	if err != nil {
		slog.Warn("failed to list rex clients", "error", err)
		return
	}

	clients, err := appClients(out)
	if err != nil {
		slog.Warn("failed to read rex clients", "error", err)
		return
	}
	if len(clients) == 0 {
		slog.Warn("no Rex app is connected; open Rex and sync again to apply the theme and settings")
		return
	}

	for _, id := range clients {
		if err := util.Run("", "rex", "-C", id, "do", "client.theme.import", "path="+theme); err != nil {
			slog.Warn("failed to import rex theme; Rex needs Remote Control on (Settings > General)", "client", id, "error", err)
		}
		if err := util.Run("", "rex", "-C", id, "do", settings); err != nil {
			slog.Warn("failed to apply rex settings", "client", id, "error", err)
		}
	}
}

type clientList struct {
	Clients []struct {
		ClientID        string `json:"client_id"`
		ConnectionState string `json:"connection_state"`
		Info            struct {
			Kind string `json:"kind"`
		} `json:"info"`
	} `json:"clients"`
}

func appClients(data []byte) ([]string, error) {
	var list clientList
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, fmt.Errorf("failed to parse rex client list: %w", err)
	}

	var ids []string
	for _, c := range list.Clients {
		if c.Info.Kind == "app" && c.ConnectionState == "connected" {
			ids = append(ids, c.ClientID)
		}
	}
	return ids, nil
}
