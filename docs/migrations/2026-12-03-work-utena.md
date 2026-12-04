# Utena server: setting up the work and personal machines

The `work` profile runs one utena server as a LaunchAgent (`sh.shizuku.utena-server`, SQLite at `~/utena/record.db`) next to a Dolt server for `work` commands (`sh.shizuku.utena-dolt`, data in `~/utena/dolt`) and points the utena CLI at it on `http://127.0.0.1:8484`. The `personal` profile runs no server and no Dolt: its CLI uses the homelab server, whose URL you keep in `~/.config/shizuku/secrets.env`. `sync` never removes anything, so a work machine that had the old utena keeps its pieces until you remove them. Run the steps below once, in this order: sync, token, install. Nothing here contains a secret value.

## 1. Work: Pre-checks

```bash
lsof -nP -iTCP:8484 -sTCP:LISTEN
lsof -nP -iTCP:3333 -sTCP:LISTEN
lsof -nP -iTCP:31411 -sTCP:LISTEN
lsof +D ~/utena/dolt
pgrep -fl utena
launchctl list | grep -i utena
ls ~/Library/LaunchAgents | grep -i utena
```

8484 and 31411 must print nothing (31411 is Dolt's port; never use 3308, which is bd's own default), and `~/utena/dolt` must not be in use by another Dolt (an `lsof` error there on a first run only means the directory does not exist yet). 3333 and `pgrep` show the old utena daemon: quit it. Remove an old agent with `launchctl bootout gui/$(id -u)/LABEL` and delete its plist. Check that no cloud sync or backup tool copies `~/utena`: a synced SQLite `-wal` file can corrupt the database.

## 2. Work: Sync

From the dotfiles checkout:

```bash
git pull --ff-only
task run -- --profile work sync
```

This writes the two LaunchAgent plists (server and Dolt) and `client.server` in `~/Library/Application Support/utena/config.json` (the other keys stay), removes the old `~/.config/utena/daemon.json` and `theme.json`, and unsets `hook.utena.*`. Nothing is loaded yet. The profile comes from `--profile` or `profile:` in `~/.config/shizuku/shizuku.yml`.

## 3. Work: Token

The server exits without a token of at least 32 characters, so create it before the install loads the agent. The command creates the file once and never prints it:

```bash
f="$HOME/Library/Application Support/utena/token"
mkdir -p "$(dirname "$f")"
[ -e "$f" ] || ( umask 077; openssl rand -hex 32 > "$f" )
```

## 4. Work: Install

```bash
task run -- --profile work install
```

This installs `dolt` and `bd` with brew, builds utena `next` into `~/go/bin`, creates `~/utena/dolt`, and loads the Dolt agent and then the server agent. The first `utena work` or `project` command creates the database `ut` in Dolt; there is nothing to run. If it reports a launchctl error for either agent, run it again.

## 5. Work: Remove the old binaries

`~/.local/bin` comes before `~/go/bin` on PATH, so the old `utena` shadows the new one for your own commands (the agent uses `~/go/bin/utena` by its full path).

```bash
rm -f ~/.local/bin/utena ~/.local/bin/utena-open
hash -r
which -a utena
```

`which -a utena` lists only `~/go/bin/utena`.

## 6. Work: Remove the rest of the old utena

```bash
claude plugin uninstall utena-claude@utena || true
claude plugin marketplace remove utena || true
f=~/.claude/settings.json; t=$(mktemp)
jq 'del(.enabledPlugins["utena-claude@utena"])' "$f" > "$t" && jq empty "$t" && cat "$t" > "$f"; rm -f "$t"
grep -rn 'utena shell-init' ~/.config/shizuku ~/.zshenv ~/.zshrc
git config --global --get-regexp '^hook\.utena'
aerospace reload-config
sketchybar --reload
```

`|| true` skips what the machine never had. The `grep` and `git config` lines must print nothing. Reload kitty (ctrl+shift+f5), restart the tuios daemon, and open new shells and Claude sessions. If `claude mcp list` shows an old utena server, remove it with `claude mcp remove -s user NAME`.

## 7. Work: Host

```bash
utena config set host NAME
```

`NAME` is your label for this machine: lowercase letters, digits and hyphens. It is stored next to `client.server`, and later syncs keep it.

## 8. Work: Check

```bash
launchctl print gui/$(id -u)/sh.shizuku.utena-server | head -5
launchctl print gui/$(id -u)/sh.shizuku.utena-dolt | head -5
ls -l ~/utena/record.db
ls ~/utena/dolt
tail ~/Library/Logs/utena-server.log
tail ~/Library/Logs/utena-dolt.log
utena host ls
```

Both agents are loaded, `record.db` and `~/utena/dolt` exist, neither log shows repeating errors, `utena host ls` lists `NAME`, and a `utena work` command no longer says "unavailable".

## Later

- `install` and `upgrade` restart the server after rebuilding utena. Only `upgrade` restarts Dolt, because it may replace the Dolt binary. Either reloads an agent whose plist changed; `sync` never touches them.
- Backup: `launchctl bootout gui/$(id -u)/sh.shizuku.utena-dolt` and `launchctl bootout gui/$(id -u)/sh.shizuku.utena-server`, copy `~/utena/dolt` and `~/utena/record.db*`, then `task run -- --profile work install`.
- Rollback: drop `SQLite` from the work profile, boot out both labels (`sh.shizuku.utena-dolt`, `sh.shizuku.utena-server`) the same way, and remove both plists in `~/Library/LaunchAgents` and both `~/.config/shizuku/<label>.loaded.plist` files. `record.db` and `~/utena/dolt` stay until you delete them.

## 9. Personal: Server URL

Add the homelab server's URL as a line in `~/.config/shizuku/secrets.env` (create the file with mode 0600 if it is missing). The URL is not a secret, but it is private, so it never goes in this repo:

```bash
UTENA_SERVER_URL=https://<your-homelab-host>
```

Open a new terminal, or run `set -a; . ~/.config/shizuku/secrets.env; set +a`, then check that the variable is set:

```bash
test -n "$UTENA_SERVER_URL" && echo set
```

On a machine that has never been synced the zsh environment file does not exist yet: sync once, add the line, open a new terminal, and sync again.

## 10. Personal: Sync

```bash
task run -- --profile personal sync
```

This sets `client.server` to `$UTENA_SERVER_URL`; with the variable unset it writes nothing. No server, no Dolt and no agent.

## 11. Personal: Token and host

Copy the homelab server's token from your password manager, then pipe it from the clipboard so it is not echoed in the terminal or stored in the repo. This assumes the homelab server uses token auth.

```bash
pbpaste | utena config set token
utena config set host NAME
```

## 12. Personal: Check

```bash
utena host ls
```

It lists `NAME`. If it says `client.server is not set`, the variable was unset when sync ran: fix `secrets.env` and sync again. The by-hand utena server is no longer needed.
