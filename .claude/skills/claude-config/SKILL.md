---
name: claude-config
description: Use when the user wants to add or remove allowed commands, plugins, env vars, MCP servers, or other fields in their shared Claude Code settings managed by shizuku. Use when they say things like "add X to my allowed commands", "add plugin Y", "add MCP server Z", or "set env var W".
---

# Claude Config Manager

The `claude` app in the shizuku library (`agents/claude`) generates `~/.claude/settings.json`, `~/.claude/CLAUDE.md` and parts of `~/.claude.json`. Never edit those files by hand; change the source below, then preview with `task run -- diff -p` and apply with `task run -- sync`.

| Change | Where |
|---|---|
| Always-on plugin, default-off plugin, marketplace, mod | `internal/data/claude.go` (`AlwaysOnPlugins`, `DefaultOffPlugins`, `Marketplaces`, `Mods`) |
| MCP server (user scope) | `internal/data/mcp.go`, wired through `UserMcpServers` in `PersonalClaudeOptions()` (personal profile only); use `${VAR}` placeholders for secrets |
| Plugins, allow rules, sandbox paths that belong to a language or program | that app's `AgentConfig()` in the shizuku repo (e.g. `languages/golang/golang.go`); `Plugins` are enabled, `DefaultOffPlugins` are registered but written as `false` |
| Allowed / denied Bash commands, tool permissions | `AllowedBashCommands` (`"cmd sub:*"`, wrapped as `Bash(...)`), `AllowedToolPermissions` in `internal/data/claude.go`; `DeniedBashCommands` in `internal/data/permissions.go`; auto mode rules in `internal/data/automode.go`. Permission changes are pinned by tests in `internal/data` |
| Env vars, default permission mode, advisor model, skill on/off, global config | `Env`, `DefaultMode`, `AdvisorModel`, `SkillOverrides`, `GlobalConfig` in `internal/data/claude.go` |
| Global CLAUDE.md | `internal/data/claude-global.md` |
| Profile differences | `PersonalClaudeOptions` / `CoderClaudeOptions` in `internal/data/claude.go` |

## Removing things

Merges into `settings.json` are additive: `enabledPlugins`, `permissions.allow`/`deny` and `extraKnownMarketplaces` entries the data no longer declares stay in the live file. After removing one from the data:

- Plugin: `claude plugin uninstall <name>@<marketplace>`
- Marketplace: `claude plugin marketplace remove <name>`
- Allow/deny rule: delete it from `~/.claude/settings.json` by hand
- MCP server: sync never removes servers from `~/.claude.json`. Delete the entry under `mcpServers` there, or run `claude mcp remove -s user NAME`

## Verify

Run `task test`, then `task run -- diff -p` and check only the intended keys change.
