package crush

import (
	"fmt"
	"log/slog"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/eleonorayaya/shizuku/app"
)

const crushVersion = "v0.104.0"

var dangerous = []string{
	"alias",
	"aria2c",
	"axel",
	"chrome",
	"curl",
	"curlie",
	"firefox",
	"http-prompt",
	"httpie",
	"links",
	"lynx",
	"nc",
	"safari",
	"scp",
	"ssh",
	"telnet",
	"w3m",
	"wget",
	"xh",
	"doas",
	"su",
	"sudo",
	"env",
	"eval",
	"nohup",
	"xargs",
	"apk",
	"apt",
	"apt-cache",
	"apt-get",
	"dnf",
	"dpkg",
	"emerge",
	"home-manager",
	"makepkg",
	"opkg",
	"pacman",
	"paru",
	"pkg",
	"pkg_add",
	"pkg_delete",
	"portage",
	"rpm",
	"yay",
	"yum",
	"zypper",
	"at",
	"batch",
	"chkconfig",
	"crontab",
	"fdisk",
	"mkfs",
	"mount",
	"parted",
	"service",
	"systemctl",
	"umount",
	"firewall-cmd",
	"ifconfig",
	"ip",
	"iptables",
	"netstat",
	"pfctl",
	"route",
	"ufw",
}

// builtinSafe lists the leading words of Crush's safe commands. Some of them
// (env, git branch, git tag, git remote, git config) are only safe in restricted
// forms, so a shared entry such as "git tag:*" is dropped here and left to
// Crush's own judgement.
var builtinSafe = []string{
	"cal",
	"date",
	"df",
	"du",
	"echo",
	"free",
	"groups",
	"hostname",
	"id",
	"ls",
	"printenv",
	"ps",
	"pwd",
	"top",
	"type",
	"uname",
	"uptime",
	"whatis",
	"whereis",
	"which",
	"whoami",
	"git blame",
	"git describe",
	"git diff",
	"git grep",
	"git log",
	"git ls-files",
	"git rev-parse",
	"git shortlog",
	"git show",
	"git status",
	"git branch",
	"git tag",
	"git remote",
	"git remote show",
	"git remote get-url",
	"git config",
	"env",
}

var protectedPaths = []string{
	"*/.git",
	"*/.git/*",
	"*/.github/*",
	"*/.husky/*",
	"*/.gitmodules",
	"*/.envrc",
	"*/.crush*",
	"*/crush.json",
	"*/crushrc",
	"*/.env",
	"*/.env.*",
	"*.pem",
	"*.key",
	"*/id_*",
	"*secret*",
	"*credential*",
	"*/taskfile*",
	"*/makefile",
	"*/scripts/*",
	"*/.pre-commit-config.yaml",
	"*/lefthook.yml",
	"*/.lefthook.yml",
	"*/.mcp.json",
	"*/mise.toml",
	"*/.mise.toml",
	"*/.vscode/*",
	"*/justfile",
}

const (
	hookCommand  = "$HOME/.config/crush/hooks/crush-permissions.sh"
	hookMatcher  = "^(edit|write|multiedit|bash)$"
	prefixSuffix = ":*"
)

var entryPattern = regexp.MustCompile(`^[A-Za-z0-9._][A-Za-z0-9._-]*( [A-Za-z0-9._-]+)*$`)

type allowPrefix struct {
	Text  string
	Guard string
}

type translation struct {
	SafeCommands  []string
	AllowPrefixes []allowPrefix
	DenyPrefixes  []string
	McpServers    map[string]map[string]any
}

func splitEntry(entry string) (string, bool) {
	return strings.CutSuffix(entry, prefixSuffix)
}

func firstWord(cmd string) string {
	word, _, _ := strings.Cut(cmd, " ")
	return word
}

func isDangerous(cmd string) bool {
	return slices.Contains(dangerous, strings.ToLower(firstWord(cmd)))
}

func coveredByBuiltin(cmd string) bool {
	for _, safe := range builtinSafe {
		if cmd == safe || strings.HasPrefix(cmd, safe+" ") {
			return true
		}
	}
	return false
}

func guardFor(cmd string) string {
	switch firstWord(cmd) {
	case "git":
		return "git"
	case "go":
		return "go"
	}
	return "none"
}

func dedupe(sources ...[]string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, src := range sources {
		for _, s := range src {
			if seen[s] {
				continue
			}
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

func mergeAllowed(policy app.AgentPolicy, agents app.AgentContext, opts Options) []string {
	sources := [][]string{policy.AllowedBashCommands}
	for _, ac := range agents.AgentConfigs {
		sources = append(sources, ac.AllowedBashCommands)
	}
	merged := slices.DeleteFunc(dedupe(sources...), func(entry string) bool {
		return slices.Contains(opts.Exclude, entry)
	})
	return dedupe(merged, opts.ExtraAllowed)
}

func mergeMcpServers(policy app.AgentPolicy, agents app.AgentContext) map[string]map[string]any {
	servers := map[string]map[string]any{}
	maps.Copy(servers, policy.UserMcpServers)
	for _, ac := range agents.AgentConfigs {
		maps.Copy(servers, ac.UserMcpServers)
	}
	return servers
}

func translate(policy app.AgentPolicy, agents app.AgentContext, opts Options) (translation, error) {
	tr := translation{
		SafeCommands:  []string{},
		AllowPrefixes: []allowPrefix{},
		DenyPrefixes:  []string{},
		McpServers:    mergeMcpServers(policy, agents),
	}

	for _, entry := range mergeAllowed(policy, agents, opts) {
		cmd, isPrefix := splitEntry(entry)
		if !entryPattern.MatchString(cmd) {
			slog.Warn("skipping allow entry the crush hook cannot express safely", "entry", entry)
			continue
		}
		if isDangerous(cmd) {
			slog.Warn("skipping allow entry for a program on crush's dangerous list", "entry", entry)
			continue
		}
		if !isPrefix {
			tr.SafeCommands = append(tr.SafeCommands, cmd)
			continue
		}
		if coveredByBuiltin(cmd) {
			continue
		}
		tr.AllowPrefixes = append(tr.AllowPrefixes, allowPrefix{Text: cmd, Guard: guardFor(cmd)})
	}

	for _, entry := range dedupe(policy.DeniedBashCommands) {
		cmd, _ := splitEntry(entry)
		if !entryPattern.MatchString(cmd) {
			return translation{}, fmt.Errorf("deny entry %q cannot be expressed in the crush hook", entry)
		}
		if !slices.Contains(tr.DenyPrefixes, cmd) {
			tr.DenyPrefixes = append(tr.DenyPrefixes, cmd)
		}
	}

	return tr, nil
}

func (tr translation) config() map[string]any {
	config := map[string]any{
		"permissions": map[string]any{
			"safe_commands": tr.SafeCommands,
		},
		"hooks": map[string]any{
			"PreToolUse": []any{
				map[string]any{
					"name":    "crush-permissions",
					"matcher": hookMatcher,
					"command": hookCommand,
					"timeout": 5,
				},
			},
		},
	}
	if len(tr.McpServers) > 0 {
		config["mcp"] = tr.McpServers
	}
	return config
}
