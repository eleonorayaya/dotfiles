# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project Overview

Shizuku is a Go library for managing dotfiles. It generates files from templates, downloads remote resources, and syncs everything to the appropriate destinations. Consumers compose their own personal binary by instantiating a `shizuku.Builder`, registering apps from the shared library (or their own), and supplying their own user data.

Apps are organized into three categories — `languages/` (toolchains), `programs/` (regular programs), and `agents/` (agentic coding tools) — and synced in that order so later categories can consume outputs from earlier ones.

The canonical consumer lives at `examples/eleonora/` and compiles to the `shizuku` binary. Other users can `go get github.com/eleonorayaya/shizuku` and build their own entry point.

## Development Commands

Always use `task <target>` (`task build`, `task test`, `task lint`) to build, test, lint and run: never `go build`, `go test`, `go fmt`, `golangci-lint`, `go run` or `./out/shizuku`. Run the CLI through `task run -- <args>`, e.g. `task run -- diff -p` to preview and `task run -- sync` to apply.

## Code Architecture

Side effects like remote resource fetching or exec commands belong in an app's `Sync()` only, not in `Generate()`. Files in an app's embedded `contents/` ending in `.tmpl` are expanded with Go `text/template` (no HTML escaping) and lose the extension; other files are copied as-is. Use the `/app` skill to add or change an app.

### Declaring Agent Requirements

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

### OpenCode

`AgentConfig.SafeBashCommands` lists the commands the owner accepts running unprompted in an agent with no sandbox: read-only commands, `task build|test|lint|fmt` (they run the Taskfile), and utena's day-to-day commands that change only utena's state (`agent send`, `work note|tag|close|new|take|release`). Adding one is a permission decision, reviewed through the pinned test in `examples/eleonora/data`. `AllowedBashCommands` is what Claude takes in addition (it is not enforced as sandbox-only there: `coder` has no sandbox); `agents/opencode` never reads it, so a new `AllowedBashCommands` entry asks in OpenCode until it moves to Safe. `agents/opencode` renders Safe as allows into `~/.config/opencode/opencode.jsonc` (`PREFIX:*` becomes `PREFIX *`), `SandboxExcludedCommands` as asks before them, so a Safe entry beats a matching exclusion (that is how `utena *` leaves Claude's sandbox yet its Safe subset is allowed), and `Options.DeniedBashCommands` as denies, last, because OpenCode applies rules in file order and the last match wins. The secret patterns for read and edit and the guard asks (redirects, `--output`, `--watch`, `gh * -w*`, ...) are OpenCode-only and live in `contents/opencode.jsonc.tmpl`. `data/permissions.go` holds the deny list both agents use. The homelab provider holds `{env:...}` placeholders only, never values.

## Go Build Cache

`shizuku clean [app...]` runs `Clean(ctx)` on every app in the profile that implements `app.Cleaner` (or only the named ones), printing what each deletes and its size. It has no dry-run flag because `diff` is the only preview command; a Cleaner prints its plan, then deletes. Only caches the tool already knows about belong in a `Clean()`. The `golang` app's `Clean()` (constants in `languages/golang/cache.go`) covers: the Go build cache (`go clean -cache` when `go env GOCACHE` is over `cacheLimitBytes`, 20 GB); the golangci-lint cache (`golangci-lint cache clean` when the `Dir` from `golangci-lint cache status` is over `lintCacheLimitBytes`, 5 GB; skipped if it is not installed); and `go-build*` directories directly in the OS temp dir not modified for `tempDirMaxAge` (24 h), each printed with its size. Go itself only drops entries unused for 5 days, which let many agent checkouts fill the disk. Nothing runs it on a timer: run `task run -- clean` when the disk fills.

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

`styles.ThemeColors` has a 16-color terminal `Palette` and role fields (`Keyword`, `String`, `Path`, `Added`, …). Terminal palettes read `Palette`; everything else reads roles. `styles.WithTheme` fills empty roles from the palette. Every theme must be listed in `styles/themes/themes.go` (`themes.All`), which the tests check.

Import iTerm2 schemes with `task theme:import -- [-name X] [-primary magenta] <file-or-url>...` (flags before files). It writes `styles/themes/<name>.go`, registers it in `themes.All`, and prints low-contrast warnings.

## Profiles

The base profile is server-safe. `desktop` holds macOS apps, languages and agents; `work` and `personal` use `shizuku.Extends("desktop")`. Only add apps to the base if they work on Debian/Ubuntu.

No profile but `work` runs a utena server: `work` runs one as a LaunchAgent on SQLite and points the utena CLI at it on localhost, and `personal` points the CLI at the homelab server, whose URL is not in the repo: `main.go` passes `os.Getenv("UTENA_SERVER_URL")`, which `~/.config/shizuku/secrets.env` provides in every zsh (utena has no env var for `client.server`). Both set `utena.Options{ServerURL}` in `examples/eleonora/main.go`; the server needs a token before it starts, and tokens are never in this repo.

`coder` is base plus a remote-workspace variant, `data.CoderClaudeOptions()` (`Remote: true` skips the sandbox, the `disableClaudeAiConnectors` deletion and `~/.claude.json`). The root `install.sh` bootstraps it on a Linux workspace.

## Managing Shared Claude Code Settings

The `claude` shizuku app manages `~/.claude/settings.json` with additive merges for `enabledPlugins` and `permissions.allow`: removing an entry from the data leaves it in the live file, so a dropped plugin also needs `claude plugin uninstall <name>@<marketplace>` and a dropped allow rule a hand edit. To add allowed commands, plugins, or other managed fields, use the `/claude-config` skill. A declared marketplace's `source` (`repo`, `path`, `ref`) in `extraKnownMarketplaces` is rewritten on every sync, so a changed repo or ref reaches machines that already have the entry; other keys of that entry, and marketplaces the data doesn't declare, are kept.

Claude Code mods are plugins, so `claude.Options.Mods` takes `app.Mod` entries. Each one registers its marketplace (which defaults to the mod name), enables `<name>@<marketplace>`, and merges `Options` into `pluginConfigs.<id>.options`. Option keys the mod doesn't set keep whatever the user picked in `/config`. `ThemeOptions` derives options from the shizuku theme, and explicit `Options` override them.
MCP servers go in user scope: `claude.Options.UserMcpServers` and an app's `AgentConfig.UserMcpServers` are merged into `mcpServers` in `~/.claude.json` (`data.McpServers()` feeds the former, with `${VAR}` placeholders for secrets, and only `data.PersonalClaudeOptions()` sets it, so homeassistant, finance (Sure; named finance because Sure rejects a client name containing "Sure"), zoo and bambuddy-local are always on in personal sessions only, not on desktop, work or coder; the `kubernetes` app registers its read-only `kubernetes-mcp-server` through the latter). Sync only adds or updates servers there and never removes one from user scope: a server dropped from the data stays live until you delete it from `~/.claude.json` or run `claude mcp remove -s user NAME`. Plugins declared in `Plugins` (apps) or `AlwaysOnPlugins` are enabled in every session. Plugins listed in `DefaultOffPlugins` (an app's `AgentConfig` or `claude.Options`) keep their marketplace registered but are written as `false` on every sync, overwriting a user-scope `true`, unless the same plugin is also declared enabled elsewhere; the golang, typescript, rust, lua and swift apps declare their LSP plugin this way, and `data.ClaudeOptions()` does the same for `bubbletea-tui`. Turn one on for a project or session with `claude plugin enable <name>@<marketplace> --scope project` (or `local`); a user-scope enable is reverted by the next sync. The generated `shizuku.zshenv` (via `EnvSetup.ZshenvScripts`) sources `~/.config/shizuku/secrets.env` (untracked, `set -a`) if it exists, so the `${VAR}` placeholders resolve in every zsh. `DisableClaudeAiConnectors` sets `disableClaudeAiConnectors` per profile (the personal profile uses `data.PersonalClaudeOptions()`). The `utena` app installs `utena` `main` and loads its zsh completion. It registers the `utena` marketplace (`eleonorayaya/utena`, pinned to `ref` `main`, the branch that ships the `utena` plugin) and enables `utena@utena` wherever the app is enabled. `Sync` also writes `~/.config/utena/theme.json` from `programs/utena/contents/theme.json.tmpl` (utena's theme schema: `name`, `base` from `Theme.Type`, and `tokens`: the keys utena already reads plus the 46 design roles, each mapped to a `ThemeColors` field; it is not part of the LaunchAgents file map). It also lets `utena` out of Claude's sandbox (`SandboxExcludedCommands`) because the server's host is not in the repo. With `Options.ServerURL` set, `AgentConfig` also adds that URL's host (no port, scheme or path) to `SandboxAllowedDomains`, which the claude app merges into `sandbox.network.allowedDomains` additively and without duplicates; only a named host is added: an unset, scheme-less, malformed, host-less or non-http(s) URL, an IP literal (IPv6, IPv4 or a numeric form like `127.1`), `localhost` (so the work profile's loopback URL `http://127.0.0.1:8484` adds nothing and never widens the sandbox towards Dolt), and a name with a trailing dot, an underscore or non-ASCII characters (fail closed: the prompt stays) all add nothing. The host is never logged, is stored as typed (not lowercased), and a host that changed stays in the live file until removed by hand. With `Options.ServerURL`, `Sync` sets only `client.server` in `~/Library/Application Support/utena/config.json`, a read-modify-write like `~/.claude.json` (`host`, `work`, other keys, the file mode and the separate token file are kept; an up-to-date file is not rewritten). An empty `ServerURL` (desktop, or personal with `UTENA_SERVER_URL` unset) writes nothing and logs nothing. With `Options.SQLite`, `Generate` writes the LaunchAgent plist `sh.shizuku.utena-server` (`utena server --sqlite PATH`, log `~/Library/Logs/utena-server.log`; a `.bak` of a plist may appear next to it, as with any synced file) and `Sync` places it without touching launchd. It also writes a second LaunchAgent, `sh.shizuku.utena-dolt` (`dolt sql-server` on 127.0.0.1:31411, data in `~/utena/dolt`, log `~/Library/Logs/utena-dolt.log`); the host and port are utena's `work` defaults, so nothing is written to config.json, and they must change together if those defaults do. Dolt's root user has no password, so never widen its host. A third LaunchAgent, `sh.shizuku.utena-bd`, runs the work sidecar `utena server bd` (`bd init` on first use, then `bd serve` on `UTENA_WORK_SERVE_ADDR` `127.0.0.1:31412`, log `~/Library/Logs/utena-bd.log`); the server's plist sets the same `UTENA_WORK_SERVE_ADDR`, and both use utena's default work dir, where the sidecar writes the token the server reads. `Install` also installs `dolt` and `bd` with brew, then for each agent (Dolt first, then the bd sidecar, then the utena server) loads it with `launchctl bootstrap` if it isn't loaded and reloads it (`bootout`, then `bootstrap`) only when the plist differs from the copy kept in `~/.config/shizuku/<label>.loaded.plist`, because launchd keeps its own copy from load time. The bd sidecar and the utena server are restarted with `launchctl kickstart -k` right after rebuilding utena; Dolt only on `upgrade`. If a reload fails, run `install` again. Personal runs neither agent.

The claude app also generates a Claude Code custom theme at `~/.claude/themes/shizuku.json` (base `light`/`dark` from `Theme.Type`, token overrides from `ThemeColors`; see `agents/claude/theme.go`) and selects it with `"theme": "custom:shizuku"` in settings.json.

## Coding Style

### Comments
Do not add comments unless explicitly asked.

### Use Existing Utilities
Check the `util` package for an existing helper before writing file operations or other common tasks.

### Errors
Wrap every returned error with context: `fmt.Errorf("descriptive context: %w", err)`.
