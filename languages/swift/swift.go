package swift

import (
	"github.com/eleonorayaya/shizuku/app"
)

type App struct{}

func New() *App {
	return &App{}
}

func (a *App) Name() string {
	return "swift"
}

func (a *App) Install(ctx *app.Context) error {
	return nil
}

func (a *App) AgentConfig() app.AgentConfig {
	return app.AgentConfig{
		DefaultOffPlugins: []string{
			"swift-lsp@claude-plugins-official",
		},
		Marketplaces: map[string]app.Marketplace{
			"claude-plugins-official": {Repo: "anthropics/claude-plugins-official"},
		},
		AllowedBashCommands: []string{
			"swift build:*",
		},
		SandboxAllowWrite: []string{
			"~/Library/Developer/",
		},
		SandboxExcludedCommands: []string{
			"swift *",
		},
	}
}
