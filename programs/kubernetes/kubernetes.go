package kubernetes

import (
	"embed"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/eleonorayaya/shizuku/app"
	"github.com/eleonorayaya/shizuku/util"
)

//go:embed all:contents
var contents embed.FS

const McpServerName = "kubernetes"

var destDirs = map[string]string{
	"k9s":                   "Library/Application Support/k9s",
	"kubernetes-mcp-server": ".config/kubernetes-mcp-server",
}

func McpServer() map[string]any {
	home, err := os.UserHomeDir()
	if err != nil {
		home = "${HOME}"
	}
	return map[string]any{
		"type":    "stdio",
		"command": "kubernetes-mcp-server",
		"args":    []string{"--config", filepath.Join(home, ".config/kubernetes-mcp-server/config.toml")},
	}
}

type App struct{}

func New() *App {
	return &App{}
}

func (a *App) Name() string {
	return "kubernetes"
}

func (a *App) AgentConfig() app.AgentConfig {
	return app.AgentConfig{
		UserMcpServers: map[string]map[string]any{McpServerName: McpServer()},
	}
}

func (a *App) Install(ctx *app.Context) error {
	if err := util.AddTap("derailed/k9s"); err != nil {
		return fmt.Errorf("failed to add tap: %w", err)
	}

	if err := util.InstallBrewPackage("derailed/k9s/k9s", false); err != nil {
		return fmt.Errorf("failed to install k9s: %w", err)
	}

	if err := util.InstallBrewPackage("kubernetes-cli", false); err != nil {
		return fmt.Errorf("failed to install kubectl: %w", err)
	}

	if err := util.InstallBrewPackage("kubernetes-mcp-server", false); err != nil {
		return fmt.Errorf("failed to install kubernetes-mcp-server: %w", err)
	}

	return nil
}

func (a *App) Generate(ctx *app.Context) (*app.GenerateResult, error) {
	data := map[string]any{
		"Styles": ctx.Styles,
	}

	fileMap, err := app.GenerateAppFiles("kubernetes", contents, data, ctx.OutDir)
	if err != nil {
		return nil, fmt.Errorf("failed to generate app files: %w", err)
	}

	homeFileMap := make(map[string]string, len(fileMap))
	for fileName, filePath := range fileMap {
		dir, rest, _ := strings.Cut(fileName, "/")
		destDir, ok := destDirs[dir]
		if !ok {
			return nil, fmt.Errorf("no destination for %s", fileName)
		}
		homeFileMap[path.Join(destDir, rest)] = filePath
	}

	return &app.GenerateResult{
		FileMap: homeFileMap,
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
