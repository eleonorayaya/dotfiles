# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project Overview

This repo is Eleonora's dotfiles. It is a consumer of the shizuku library (`github.com/mole-squad/shizuku`), which holds the apps (languages, programs, agents), the builder, the package installer, themes and the CLI. Nothing generic lives here: the library code, its templates and its CLAUDE.md pieces are in the shizuku repo. What stays here is eleonora-specific: the entry point, the personal data, install and release.

- `cmd/shizuku/main.go`: the entry point. It builds a `shizuku.Builder`, registers the apps per profile and adds the `update` command. The binary is named `shizuku` (`install.sh`, `pkg.SelfUpdate` and the release asset names depend on it).
- `internal/data`: personal values passed to library apps through their typed `Options` (Claude, OpenCode, git identities, aerospace workspaces, terminal aliases, MCP servers, permissions, the pill-footer mod).
- `internal/wallpaper`: wallpaper images embedded in the binary and handed to `desktoppr.Options{Wallpaper, Files}`.
- `install.sh`, `.goreleaser.yaml`, `.github/workflows/release.yml`: bootstrap a Linux workspace and publish the binary on every push to `main`.
- `.github/workflows/ci.yml`: `task build`, `task test`, `task lint` and a gofmt check on pull requests and `main`.

To add or change an app, edit the shizuku repo and bump the module here (`go get github.com/mole-squad/shizuku@main`). Behavior that is personal goes in `internal/data` as an option value, not in the library.

## Development Commands

Always use `task <target>` (`task build`, `task test`, `task lint`) to build, test, lint and run: never `go build`, `go test`, `go fmt`, `golangci-lint`, `go run` or `./out/shizuku`. Run the CLI through `task run -- <args>`, e.g. `task run -- diff -p` to preview and `task run -- sync` to apply.

## Profiles

The base profile is server-safe. `desktop` holds macOS apps, languages and agents; `work` and `personal` use `shizuku.Extends("desktop")`. Only add apps to the base if they work on Debian/Ubuntu. Terminal aliases for desktop-only tools (glow, tofu) are added by `data.DesktopTerminalOptions()`, which the `desktop` profile registers over the base `terminal` app.

No profile but `work` runs a utena server: `work` runs one as a LaunchAgent on SQLite and points the utena CLI at it on localhost, and `personal` points the CLI at a remote server whose URL is not in the repo: `main.go` passes `os.Getenv("UTENA_SERVER_URL")`, which `~/.config/shizuku/secrets.env` provides in every zsh. Tokens are never in this repo.

`coder` is base plus a remote-workspace variant, `data.CoderClaudeOptions()` (`Remote: true` skips the sandbox, the `disableClaudeAiConnectors` deletion and `~/.claude.json`). The root `install.sh` bootstraps it on a Linux workspace.

## Agent Data

`data.ClaudeOptions()`, `data.PersonalClaudeOptions()` and `data.CoderClaudeOptions()` feed the `claude` app; `data.McpServers()` uses `${VAR}` placeholders for secrets and only `data.PersonalClaudeOptions()` sets it, so those servers are on in personal sessions only. Never put a token or a host in this data.

`AgentConfig.SafeBashCommands` (set by library apps) and the permission lists in `internal/data/permissions.go` are permission decisions: adding one is reviewed through the pinned tests in `internal/data`. `data/permissions.go` holds the deny list both Claude and OpenCode use.

## Releases

`.github/workflows/release.yml` runs on every push to `main` (docs-only changes are ignored): it tests, tags the next patch version and runs goreleaser on `./cmd/shizuku`, publishing `shizuku_<os>_<arch>.tar.gz`. Keep the binary name `shizuku` or `install.sh` and `shizuku update` break.

## Coding Style

### Comments
Do not add comments unless explicitly asked.

### Use Existing Utilities
Check the shizuku `util` package for an existing helper before writing file operations or other common tasks.

### Errors
Wrap every returned error with context: `fmt.Errorf("descriptive context: %w", err)`.
