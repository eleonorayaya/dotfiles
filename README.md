# Dotfiles

Eleonora's dotfiles. The tool that generates and syncs them is [shizuku](https://github.com/mole-squad/shizuku), a Go library; this repo is its consumer: it picks the apps, supplies the personal data, and builds the CLI. `go install` names the binary `dotfiles`; the release assets and `task build` name it `shizuku`.

## Layout

- `main.go`: the entry point (one `package main` at the repo root, so `go install github.com/eleonorayaya/dotfiles@latest` works) and the `update` command.
- `profiles.go`: which apps each profile (base, `coder`, `desktop`, `work`, `personal`) gets, and how they differ.
- `<app>.go` (`aerospace.go`, `claude.go`, `opencode.go`, `git.go`, `terminal.go`, `rex.go`, `k9s.go`, `sketchybar.go`, `helix.go`, `glow.go`, `fastfetch.go`, `wallpaper.go`): that app's personal options. `claude.go` also holds the MCP servers and the deny list; `automode.go` the auto mode rules.
- `assets/`: wallpapers, the fastfetch logo and the global `claude-global.md`.
- `install.sh`: bootstraps a Linux workspace from the latest release.
- `.goreleaser.yaml`, `.github/workflows`: CI on pull requests and `main`, and the release that publishes the binary.
- `.claude/skills/claude-config`: how to change the Claude settings this repo generates.

To add or change an app, edit the shizuku repo and bump the module here (`go get github.com/mole-squad/shizuku@main`); personal values go in the app's file here.

## Development

```sh
task build
task test
task lint
task run -- diff -p personal
```

`task run -- sync` applies the generated files to the machine.

## Servers

The base profile is a minimal, server-safe set: git, zsh (vi-mode + oh-my-posh), helix, bat, lsd. On Debian/Ubuntu it installs via apt, falling back to GitHub release binaries in `~/.local/bin`.

```sh
mkdir -p ~/.local/bin
curl -fsSL https://github.com/eleonorayaya/dotfiles/releases/latest/download/shizuku_linux_$(dpkg --print-architecture).tar.gz \
  | tar -xz -C ~/.local/bin shizuku
~/.local/bin/shizuku install && ~/.local/bin/shizuku sync
```

Update later with `shizuku update` (without Go on `PATH` it downloads the latest release over the running binary; with Go it runs `go install github.com/eleonorayaya/dotfiles@latest`, which writes a separate `dotfiles` binary to Go's bin directory), and upgrade installed packages with `shizuku upgrade`.

On a desktop, set a profile: `shizuku config set profile personal` (or `work`). Both extend the `desktop` profile.
