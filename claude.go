package main

import (
	_ "embed"
	"slices"
	"strings"

	"github.com/mole-squad/shizuku/agents/claude"
	"github.com/mole-squad/shizuku/app"
	"github.com/mole-squad/shizuku/styles"
)

//go:embed assets/claude-global.md
var claudeMD string

func personalClaudeOptions() claude.Options {
	opts := claudeOptions()
	opts.DisableClaudeAiConnectors = true
	opts.UserMcpServers = mcpServers()
	return opts
}

func coderClaudeOptions() claude.Options {
	opts := claudeOptions()
	opts.Remote = true
	opts.GlobalConfig = nil
	opts.TrustedDirectories = nil
	opts.SandboxAllowedDomains = nil
	opts.SandboxAllowWrite = nil
	opts.AllowedBashCommands = slices.DeleteFunc(slices.Clone(opts.AllowedBashCommands), func(c string) bool {
		return strings.HasPrefix(c, "brew ")
	})
	return opts
}

func claudeOptions() claude.Options {
	autoCompactEnabled := true
	return claude.Options{
		ClaudeMD: claudeMD,
		Marketplaces: map[string]app.Marketplace{
			"eleonorayaya-claude-code": {Repo: "eleonorayaya/claude-plugins"},
		},
		AlwaysOnPlugins: []string{
			"better-claude@eleonorayaya-claude-code",
			"git-workflows@eleonorayaya-claude-code",
		},
		DefaultOffPlugins: []string{
			"bubbletea-tui@eleonorayaya-claude-code",
		},
		Mods: []app.Mod{
			pillFooter(),
		},
		Env: map[string]string{
			"CLAUDE_CODE_DISABLE_ADAPTIVE_THINKING": "1",
			"CLAUDE_CODE_EXPERIMENTAL_AGENT_TEAMS":  "1",
			"CLAUDE_CODE_EXPERIMENTAL_CODE_MODE":    "1",
			"JEST_WATCHMAN":                         "false",
		},
		GlobalConfig: map[string]any{
			"leftArrowOpensAgents":  false,
			"prStatusFooterEnabled": false,
		},
		AutoCompactEnabled: &autoCompactEnabled,
		AutoCompactPercent: 90,
		TrustedDirectories: []string{"~/utena/workspaces"},
		RemoveStatusLine:   true,
		AutoMode:           autoModeRules,
		SandboxAllowedDomains: []string{
			"api.anthropic.com",
			"code.claude.com",
			"formulae.brew.sh",
			"versions.backstage.io",
		},
		SandboxAllowWrite: []string{
			"/tmp",
			"/private/tmp",
			"/dev/ptmx",
			"/dev/ttys*",
			"~/.docker",
			"~/.colima",
			"~/utena/repos",
		},
		SandboxExcludedCommands: []string{
			"shizuku sync",
			"shizuku sync *",
			"claude plugin eval",
			"claude plugin eval *",
		},
		AllowedBashCommands: []string{
			"brew --prefix:*",
			"npx nx:*",
			"utena:*",
		},
		AllowedToolPermissions: []string{
			"Read(//tmp/**)",
			"Edit(//tmp/**)",
		},
		DeniedBashCommands: deniedBashCommands,
		DefaultMode:        "auto",
		AdvisorModel:       "opus",
		SkillOverrides: map[string]string{
			"anthropic-skills:artifact-emulator": "off",
			"anthropic-skills:built-in-browser":  "off",
			"anthropic-skills:chrome-browser":    "off",
			"anthropic-skills:computer-use":      "off",
			"anthropic-skills:deep-research":     "off",
			"anthropic-skills:docs":              "off",
			"anthropic-skills:docx":              "off",
			"anthropic-skills:google-workspace":  "off",
			"anthropic-skills:import-memory":     "off",
			"anthropic-skills:morning":           "off",
			"anthropic-skills:pdf":               "off",
			"anthropic-skills:pptx":              "off",
			"anthropic-skills:xlsx":              "off",
		},
	}
}

var deniedBashCommands = []string{
	"aws",
	"aws:*",
}

func mcpServers() map[string]map[string]any {
	return map[string]map[string]any{
		"homeassistant": {
			"type": "http",
			"url":  "https://homeassistant.home.tennyson.io/api/hass_mcp",
			"headers": map[string]any{
				"Authorization": "Bearer ${HOMEASSISTANT_TOKEN}",
			},
		},
		"finance": {
			"type": "http",
			"url":  "https://${SURE_HOST}/mcp",
		},
		"zoo": {
			"type":    "stdio",
			"command": "uvx",
			"args":    []string{"zoo-mcp"},
		},
		"bambuddy-local": {
			"type":    "stdio",
			"command": "uvx",
			"args":    []string{"--with", "mcp==1.30.0", "bambuddy-mcp@0.2.0"},
			"env": map[string]any{
				"BAMBUDDY_URL":     "${BAMBUDDY_URL}",
				"BAMBUDDY_API_KEY": "${BAMBUDDY_API_KEY}",
			},
		},
	}
}

func pillFooter() app.Mod {
	return app.Mod{
		Name:         "pill-footer",
		Marketplace:  "eleonorayaya-claude-code",
		Repo:         "eleonorayaya/claude-plugins",
		ThemeOptions: pillFooterThemeOptions,
	}
}

func pillFooterThemeOptions(theme styles.Theme) map[string]any {
	c := theme.Colors
	colors := map[string]string{
		"modelText":       c.TextOnSurface,
		"heartColor":      c.PrimaryVariant,
		"emptyHeartColor": c.SurfaceBorder,
		"separatorColor":  c.TextOnSurfaceMuted,
	}
	options := map[string]any{}
	for key, color := range colors {
		if color != "" {
			options[key] = color
		}
	}
	return options
}
