package data

import (
	_ "embed"
	"maps"
	"slices"
	"strings"

	"github.com/eleonorayaya/shizuku/agents/claude"
	"github.com/eleonorayaya/shizuku/app"
)

//go:embed claude-global.md
var claudeMD string

func PersonalClaudeOptions() claude.Options {
	opts := ClaudeOptions()
	opts.DisableClaudeAiConnectors = true
	opts.UserMcpServers = McpServers()
	opts.AutoMode = personalAutoModeRules()
	opts.Env = maps.Clone(opts.Env)
	opts.Env["GIT_WORKFLOWS_MERGE_REPO"] = "mole-squad/utena"
	opts.Env["GIT_WORKFLOWS_MERGE_CWD"] = "~/utena/workspaces/orchestration"
	return opts
}

func CoderClaudeOptions() claude.Options {
	opts := ClaudeOptions()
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

func ClaudeOptions() claude.Options {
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
			claude.PillFooter(),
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
