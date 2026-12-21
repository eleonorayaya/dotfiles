# Dotfiles

Eleonora's dotfiles. The tool that generates and syncs them is [shizuku](https://github.com/mole-squad/shizuku), a Go library; this repo is its consumer: it picks the apps, supplies the personal data, and builds the `shizuku` binary.

## Layout

- `cmd/shizuku`: the entry point. Builds a `shizuku.Builder` with the apps for each profile (base, `coder`, `desktop`, `work`, `personal`).
- `internal/data`: personal data fed to the apps (Claude and OpenCode options, git identities, aerospace workspaces, terminal aliases, MCP servers, permissions).
- `internal/wallpaper`: the wallpaper images embedded in the binary.
- `install.sh`: bootstraps a Linux workspace from the latest release.
- `.goreleaser.yaml`, `.github/workflows`: CI on pull requests and `main`, and the release that publishes the binary.
- `.claude/skills/claude-config`: how to change the Claude settings this repo generates.

To add or change an app, edit the shizuku repo and bump the module here (`go get github.com/mole-squad/shizuku@main`); personal values go in `internal/data`.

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

Update later with `shizuku update` (downloads the latest release when there is no source checkout), and upgrade installed packages with `shizuku upgrade`.

On a desktop, set a profile: `shizuku config set profile personal` (or `work`). Both extend the `desktop` profile.
