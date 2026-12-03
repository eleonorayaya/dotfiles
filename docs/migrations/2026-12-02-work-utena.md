# Work machine: utena next and the record service

The `work` profile installs utena `next` (as `desktop` does) and now also runs the utena record service: `utena server` as the LaunchAgent `sh.shizuku.utena-server` on 127.0.0.1:7400, keeping its record in SQLite at `~/utena/record.db`. No database server is installed. The old utena (daemon, binaries, Claude plugin and marketplace, git hook) was removed from the dotfiles but `sync` never deletes anything, so the old pieces stay on a machine that had them. Run the steps below once on the work machine, in this order. A machine that never had the old utena can skip steps 3 (old binaries), 6, 7 and 8.

Run `task` commands from the dotfiles checkout. Nothing below contains a secret value: the token is generated and piped, never printed.

## 1. Pre-checks

```bash
lsof -nP -iTCP:7400 -sTCP:LISTEN
lsof -nP -iTCP:3333 -sTCP:LISTEN
pgrep -fl utena
launchctl list | grep -i utena
ls ~/Library/LaunchAgents | grep -i utena
```

- 7400 must print nothing. If another process owns it, stop it first; otherwise the server cannot bind. The port is set in code (`programs/utena/record.go`), so picking another is a code change.
- No other `utena server` may run against `~/utena/record.db`: one process owns the file, and a second one waits on the busy timeout and then fails.
- `~/utena` is also utena's workspace root. Check that no cloud sync or backup tool copies `~/utena` on this machine: a synced `record.db-wal` can corrupt the record. If one does, set `DatabaseURL: "sqlite:///ABSOLUTE/PATH"` to a directory outside it in the work block of `examples/eleonora/main.go`.
- 3333 and `pgrep` show the old utena daemon (it listened on 3333). Quit it before going on.
- The `launchctl` and `ls` lines show leftover old agents. Remove an old one with `launchctl bootout gui/$(id -u)/LABEL` and delete its plist.

## 2. Install

```bash
git pull --ff-only
task run -- --profile work install
```

The profile comes from `--profile` or `profile:` in `~/.config/shizuku/shizuku.yml`. With neither, the base profile runs and installs no utena. Install builds utena `next` into `~/go/bin`; the build includes SQLite support (no cgo, nothing else to install). It drops an old build clone that has another branch checked out.

## 3. Remove the old binaries

`~/.local/bin` comes before `~/go/bin` on PATH, so the old `utena` shadows the new one until it is gone. Do this before any `utena` command below.

```bash
rm -f ~/.local/bin/utena ~/.local/bin/utena-open
hash -r
which -a utena
git -C ~/.local/src/utena branch --show-current
```

`which -a utena` must list only `~/go/bin/utena`. The last command prints `next`.

## 4. Token

The server exits without a token of at least 32 characters, so create it before the sync starts the server agent:

```bash
openssl rand -hex 32 | utena config set token
```

`config set token` reads stdin and writes `~/Library/Application Support/utena/token` (mode 0600). Don't print or paste it.

## 5. Sync

```bash
task run -- --profile work sync
```

Sync soon after the install. Shells of the old utena ran `eval "$(utena shell-init)"`, which the new utena lacks, so env files generated earlier fail until the sync regenerates them. The sync also removes `~/.config/utena/daemon.json` and `theme.json`, unsets `hook.utena.*` in the global git config, and loads the `sh.shizuku.utena-server` LaunchAgent with `UTENA_DATABASE_URL=sqlite:`. The server creates `~/utena` (mode 0700) and `record.db` on its first start.

```bash
grep -rn 'utena shell-init' ~/.config/shizuku ~/.zshenv ~/.zshrc
```

must print nothing. Then open new shells and new Claude sessions.

## 6. Claude plugin and marketplace

```bash
claude plugin uninstall utena-claude@utena || true
claude plugin marketplace remove utena || true
f=~/.claude/settings.json; t=$(mktemp)
jq 'del(.enabledPlugins["utena-claude@utena"])' "$f" > "$t" && jq empty "$t" && cat "$t" > "$f"; rm -f "$t"
```

`|| true` skips what the machine never had. Sync only adds to `enabledPlugins`, so the `jq` line removes the entry by hand. If `claude mcp list` shows an old utena MCP server, remove it with `claude mcp remove -s user NAME`.

## 7. Git hook

```bash
git config --global --get-regexp '^hook\.utena'
```

must print nothing (the sync unset it). Hooks can also sit in a repository's own config: run `git config --local --get-regexp '^hook\.utena'` in the repositories you used with the old utena. Optionally delete stray `.utena/config.json` files in those repositories (the old per-repo `default_bundles`).

## 8. Leftover state

```bash
ls -la ~/.config/utena ~/.local/share/utena
```

Delete only old daemon state you recognise. Do not `rm -r` `~/Library/Application Support/utena` (token and `config.json`) or `~/utena/record.db*` (the record: `record.db`, `record.db-wal`, `record.db-shm`).

## 9. Regenerated configs

```bash
aerospace reload-config
sketchybar --reload
```

Reload kitty (ctrl+shift+f5) and restart the tuios daemon so they read the regenerated files.

## 10. Client setup

```bash
launchctl print gui/$(id -u)/sh.shizuku.utena-server | head -5
utena config set server http://127.0.0.1:7400
utena config set host NAME
```

The agent must be loaded. `NAME` is your label for this machine: lowercase letters, digits and hyphens.

## 11. Verify

```bash
utena host ls
ls -l ~/utena/record.db
tail ~/Library/Logs/utena-record-server.log
utena completion zsh | head
```

`utena host ls` lists `NAME`, `record.db` exists and the log shows no repeating errors.

## Notes

- This machine's record is its own. Until the planned homelab server exists, work and personal do not share one.
- One process owns `record.db`; WAL mode keeps `record.db-wal` and `record.db-shm` beside it.

## Backups

Copy the record only with the server stopped:

```bash
launchctl bootout gui/$(id -u)/sh.shizuku.utena-server
cp ~/utena/record.db* DEST/
launchctl bootstrap gui/$(id -u) ~/Library/LaunchAgents/sh.shizuku.utena-server.plist
```

`record.db*` includes `-wal` and `-shm` when present. Never copy while the server runs.

## Rollback

Remove `RecordService` and `DatabaseURL` from the work profile's `utena.Options`, then:

```bash
launchctl bootout gui/$(id -u)/sh.shizuku.utena-server
rm ~/Library/LaunchAgents/sh.shizuku.utena-server.plist
```

`~/utena/record.db*` stays until you delete it on purpose.
