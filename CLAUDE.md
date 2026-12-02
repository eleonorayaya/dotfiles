# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project Overview

Shizuku is a Go library for managing dotfiles. It generates files from templates, downloads remote resources, and syncs everything to the appropriate destinations. Consumers compose their own personal binary by instantiating a `shizuku.Builder`, registering apps from the shared library (or their own), and supplying their own user data.

Apps are organized into three categories — `languages/` (toolchains), `programs/` (regular programs), and `agents/` (agentic coding tools: `claude`, `crush`) — and synced in that order so later categories can consume outputs from earlier ones.

The canonical consumer lives at `examples/eleonora/` and compiles to the `shizuku` binary. Other users can `go get github.com/eleonorayaya/shizuku` and build their own entry point.

## Development Commands

Always use `task <target>` (`task build`, `task test`, `task lint`) to build, test, lint and run: never `go build`, `go test`, `go fmt`, `golangci-lint`, `go run` or `./out/shizuku`. Run the CLI through `task run -- <args>`, e.g. `task run -- diff -p` to preview and `task run -- sync` to apply.

## Code Architecture

Side effects like remote resource fetching or exec commands belong in an app's `Sync()` only, not in `Generate()`. Files in an app's embedded `contents/` ending in `.tmpl` are expanded with Go `text/template` (no HTML escaping) and lose the extension; other files are copied as-is. Use the `/app` skill to add or change an app.

### Declaring Agent Requirements

`app.AgentPolicy` (`app/policy.go`) holds the agent-neutral lists shared by every agent: `AllowedBashCommands`, `DeniedBashCommands` and `UserMcpServers`. An entry is a command: `PREFIX:*` means that prefix plus any arguments, and no suffix means exactly that command. An app's `AgentConfig.AllowedBashCommands` and `UserMcpServers` use the same syntax and are the app-side half of the policy. Each agent translates the policy to its own syntax and ignores what it can't express; the eleonora data builds it once in `data.AgentPolicy()`.

Any app — language, program, or otherwise — may declare what agentic coding tools need to support it by implementing `AgentConfigProvider`:

```go
func (a *App) AgentConfig() app.AgentConfig {
    return app.AgentConfig{
        Plugins:               []string{"rust-analyzer-lsp@claude-plugins-official"},
        SandboxAllowedDomains: []string{"crates.io", "docs.rs"},
        SandboxAllowWrite:     []string{"~/.cargo", "~/.rustup"},
    }
}
```

`ShellInitScripts` lists shell init lines the agent's shells need; agents implementing `app.ContextualEnvProvider` (`Env(agents AgentContext)`) receive them when the env files are generated.

The builder collects every enabled app's `AgentConfig()` into a `SyncContext` before agents run. Agents that need this data implement `ContextualSyncer` / `ContextualGenerator` and receive the context as a parameter — see `agents/claude/claude.go` for an example. This keeps language- and tool-specific data out of agent code.

### Crush

The `crush` agent (`agents/crush`) writes `~/.config/crush/crush.json` and `hooks/crush-permissions.sh` from the shared policy; every sync overwrites `crush.json`, so hand edits there are lost. Crush has no sandbox or domain setting, so `Sandbox*` fields, plugins, hooks, LSP and `BashCommandPrefix` are not translated. Exact allow entries become `permissions.safe_commands`. `PREFIX:*` entries and the deny list go into the hook, which allows only plain arguments (no quotes, `$`, chains or absolute paths: a read like `acli ... --jql "..."` still prompts), guards git and go flags, and denies `aws` in every command segment. Entries Crush's built-in safe list already covers, or that name a program on its dangerous list, are dropped; an invalid allow entry is skipped with a warning and an invalid deny entry fails `Generate`. `crush.Options.Exclude` removes shared entries Crush shouldn't take because it is unsandboxed and `ExtraAllowed` adds exact ones (both in `data/crush.go`). `agents/crush/policy.go` mirrors two lists from Crush v0.104.0; a test pins them by sha256, so re-copy them when upgrading Crush. The app-level `UserMcpServers` (kubernetes) reach Crush in every desktop-based profile; the profile-level servers reach personal only.

## Installing Packages

Use `pkg.Install(pkg.Spec{...})` in an app's `Install()`. A spec lists every source; the first that applies wins (brew on macOS; apt, then GitHub release on Linux):

```go
pkg.Spec{
    Brew: "lsd", Apt: "lsd", Bin: "lsd",
    Release: &pkg.Release{Repo: "lsd-rs/lsd", Asset: `lsd-v[0-9.]+-{arch}-unknown-linux-gnu\.tar\.gz`},
}
```

`shizuku upgrade` re-runs every app's `Install()` with the installer in upgrade mode (`pkg.SetUpgrade`). In this mode installed brew packages are upgraded, apt packages are upgraded with `--only-upgrade`, and binaries installed from GitHub releases are reinstalled from the latest release. Packages that aren't installed are skipped. Steps in `Install()` that don't go through `pkg` (e.g. `go install`, git clones) run exactly as they do for `install`, unless the app checks `pkg.Upgrading()`: the steel helix build skips when `~/.cargo/bin/hx` exists and only rebuilds on `upgrade`. `pkg.Run` is the shared command runner (`util.Run` wraps it), and `util.CloneOrPull` shallow-clones or pulls a source checkout.

`util.InstallBrewPackage` remains for macOS-only apps. Aliases that depend on an optional binary should set `Requires` so the shell stays usable if the install failed.

## Themes

`styles.ThemeColors` has a 16-color terminal `Palette` and role fields (`Keyword`, `String`, `Path`, `Added`, …). Terminal palettes (kitty, tuios) read `Palette`; everything else reads roles. `styles.WithTheme` fills empty roles from the palette. Every theme must be listed in `styles/themes/themes.go` (`themes.All`), which the tests check.

Import iTerm2 schemes with `task theme:import -- [-name X] [-primary magenta] <file-or-url>...` (flags before files). It writes `styles/themes/<name>.go`, registers it in `themes.All`, and prints low-contrast warnings.

## Profiles

The base profile is server-safe. `desktop` holds macOS apps, languages and agents; `work` and `personal` use `shizuku.Extends("desktop")`. Only add apps to the base if they work on Debian/Ubuntu.

`coder` is base plus remote-workspace variants: `tuios.Options{Remote: true}` (no laptop after-attach hook, no install) and `data.CoderClaudeOptions()` (`Remote: true` skips the sandbox, the `disableClaudeAiConnectors` deletion and `~/.claude.json`). The root `install.sh` bootstraps it on a Linux workspace.

The tuios config sets `preferred_shell = '/bin/zsh'` on every profile (`/bin/zsh` exists on macOS and on usrmerged Ubuntu; tuios falls back to `$SHELL` without it), so panes are zsh even when the tuios daemon started before `chsh`.

## Managing Shared Claude Code Settings

The `claude` shizuku app manages `~/.claude/settings.json` with additive merges for `enabledPlugins` and `permissions.allow`: removing an entry from the data leaves it in the live file, so a dropped plugin also needs `claude plugin uninstall <name>@<marketplace>` and a dropped allow rule a hand edit. To add allowed commands, plugins, or other managed fields, use the `/claude-config` skill.

Claude Code mods are plugins, so `claude.Options.Mods` takes `app.Mod` entries. Each one registers its marketplace (which defaults to the mod name), enables `<name>@<marketplace>`, and merges `Options` into `pluginConfigs.<id>.options`. Option keys the mod doesn't set keep whatever the user picked in `/config`. `ThemeOptions` derives options from the shizuku theme, and explicit `Options` override them.
MCP servers go in user scope: `claude.Options.UserMcpServers` and an app's `AgentConfig.UserMcpServers` are merged into `mcpServers` in `~/.claude.json` (`data.McpServers()` feeds the former, with `${VAR}` placeholders for secrets, and only `data.PersonalClaudeOptions()` sets it, so homeassistant, zoo and bambuddy-local are always on in personal sessions only, not on desktop, work or coder; the `kubernetes` app registers its read-only `kubernetes-mcp-server` through the latter). Sync only adds or updates servers there and never removes one from user scope: a server dropped from the data stays live until you delete it from `~/.claude.json` or run `claude mcp remove -s user NAME`. Plugins declared in `Plugins` (apps) or `AlwaysOnPlugins` are enabled in every session. Plugins listed in `DefaultOffPlugins` (an app's `AgentConfig` or `claude.Options`) keep their marketplace registered but are written as `false` on every sync, overwriting a user-scope `true`, unless the same plugin is also declared enabled elsewhere; the golang, typescript, rust, lua and swift apps declare their LSP plugin this way, and `data.ClaudeOptions()` does the same for `bubbletea-tui`. Turn one on for a project or session with `claude plugin enable <name>@<marketplace> --scope project` (or `local`); a user-scope enable is reverted by the next sync. The generated `shizuku.zshenv` (via `EnvSetup.ZshenvScripts`) sources `~/.config/shizuku/secrets.env` (untracked, `set -a`) if it exists, so the `${VAR}` placeholders resolve in every zsh. `DisableClaudeAiConnectors` sets `disableClaudeAiConnectors` per profile (the personal profile uses `data.PersonalClaudeOptions()`). The `utena` app only installs `utena` `next` and loads its zsh completion.

The claude app also generates a Claude Code custom theme at `~/.claude/themes/shizuku.json` (base `light`/`dark` from `Theme.Type`, token overrides from `ThemeColors`; see `agents/claude/theme.go`) and selects it with `"theme": "custom:shizuku"` in settings.json.

## Coding Style

### Comments
Do not add comments unless explicitly asked.

### Use Existing Utilities
Check the `util` package for an existing helper before writing file operations or other common tasks.

### Errors
Wrap every returned error with context: `fmt.Errorf("descriptive context: %w", err)`.
