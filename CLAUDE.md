# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project Overview

This repo is Eleonora's dotfiles. It is a consumer of the shizuku library (`github.com/mole-squad/shizuku`), which holds the apps (languages, programs, agents), the builder, the package installer, themes and the CLI. Nothing generic lives here: the library code, its templates and its CLAUDE.md pieces are in the shizuku repo. What stays here is eleonora-specific: the entry point, the personal data, install and release.

- `main.go`: the entry point (one `package main` at the repo root, no `internal/` or `cmd/`). It runs the builder from `profiles.go` and adds the `update` command. `update` runs `go install github.com/eleonorayaya/dotfiles@latest`, or `pkg.SelfUpdate` when Go is not on `PATH`. The CLI calls itself `dotfiles`, the name `go install` gives the binary; `newCommand()` overrides the library's help text. The released binary is named `shizuku` (`install.sh`, `pkg.SelfUpdate` and the release asset names depend on it).
- `profiles.go`: registers the apps per profile (base, `coder`, `desktop`, `work`, `personal`) and holds the differences between them.
- One file per app, named after it (`aerospace.go`, `claude.go`, `opencode.go`, `git.go`, `terminal.go`, `rex.go`, `k9s.go`, `sketchybar.go`, `helix.go`, `glow.go`, `fastfetch.go`, `wallpaper.go`): the personal values passed to that library app through its typed `Options`. `claude.go` also holds the MCP servers, the shared deny list and the pill-footer mod; `automode.go` the auto mode rules.
- `assets/`: wallpapers, the fastfetch logo and `claude-global.md`, embedded in the binary.
- `install.sh`, `.goreleaser.yaml`, `.github/workflows/release.yml`: bootstrap a Linux workspace and publish the binary on every push to `main`.
- `.github/workflows/ci.yml`: `task build`, `task test`, `task lint` and a gofmt check on pull requests and `main`.

To add or change an app, edit the shizuku repo and bump the module here (`go get github.com/mole-squad/shizuku@main`). Behavior that is personal goes in the app's file here as an option value, not in the library.

## Development Commands

Always use `task <target>` (`task build`, `task test`, `task lint`) to build, test, lint and run: never `go build`, `go test`, `go fmt`, `golangci-lint`, `go run` or `./out/shizuku`. Run the CLI through `task run -- <args>`, e.g. `task run -- diff -p` to preview and `task run -- sync` to apply.

## Profiles

The base profile is server-safe. `desktop` holds macOS apps, languages and agents; `work` and `personal` use `shizuku.Extends("desktop")`. Only add apps to the base if they work on Debian/Ubuntu. Terminal aliases for desktop-only tools (glow, tofu) are added by `desktopTerminalOptions()`, which the `desktop` profile registers over the base `terminal` app.

No profile but `work` runs a utena server: `work` runs one as a LaunchAgent on SQLite and points the utena CLI at it on localhost, and `personal` points the CLI at a remote server whose URL is not in the repo: `main.go` passes `os.Getenv("UTENA_SERVER_URL")`, which `~/.config/shizuku/secrets.env` provides in every zsh. Tokens are never in this repo.

`coder` is base plus a remote-workspace variant, `coderClaudeOptions()` (`Remote: true` skips the sandbox, the `disableClaudeAiConnectors` deletion and `~/.claude.json`). The root `install.sh` bootstraps it on a Linux workspace.

## Agent Data

`claudeOptions()`, `personalClaudeOptions()` and `coderClaudeOptions()` feed the `claude` app; `mcpServers()` uses `${VAR}` placeholders for secrets and only `personalClaudeOptions()` sets it, so those servers are on in personal sessions only. Never put a token or a host in this data.

`AgentConfig.SafeBashCommands` (set by library apps) and the permission lists (`deniedBashCommands` in `claude.go`, used by both Claude and OpenCode, and `automode.go`) are permission decisions: adding one is reviewed through the pinned tests (`automode_test.go`, `claude_test.go`, `opencode_test.go`), the only tests this repo keeps besides the help text one (`main_test.go`).

## Releases

`.github/workflows/release.yml` runs on every push to `main` (docs-only changes are ignored): it tests, tags the next patch version and runs goreleaser on the repo root, publishing `shizuku_<os>_<arch>.tar.gz`. Keep the binary name `shizuku` or `install.sh` and `shizuku update` break.

## Coding Style

### Comments
Do not add comments unless explicitly asked.

### Use Existing Utilities
Check the shizuku `util` package for an existing helper before writing file operations or other common tasks.

### Errors
Wrap every returned error with context: `fmt.Errorf("descriptive context: %w", err)`.
