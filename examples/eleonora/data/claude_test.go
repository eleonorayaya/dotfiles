package data

import (
	"github.com/eleonorayaya/shizuku/agents/claude"
	"slices"
	"strings"
	"testing"
)

func TestCoderClaudeOptionsRegisterPluginMarketplaces(t *testing.T) {
	opts := CoderClaudeOptions()
	for _, p := range append(slices.Clone(opts.AlwaysOnPlugins), opts.DefaultOffPlugins...) {
		_, marketplace, ok := strings.Cut(p, "@")
		if !ok {
			t.Fatalf("plugin %q has no marketplace", p)
		}
		if _, ok := opts.Marketplaces[marketplace]; !ok {
			t.Errorf("marketplace %q for %s is not registered", marketplace, p)
		}
	}
}

func TestBubbleteaTuiIsDefaultOff(t *testing.T) {
	opts := ClaudeOptions()
	const id = "bubbletea-tui@eleonorayaya-claude-code"
	if !slices.Contains(opts.DefaultOffPlugins, id) || slices.Contains(opts.AlwaysOnPlugins, id) {
		t.Errorf("expected %s default-off and not always-on", id)
	}
}

func TestUserMcpServersArePersonalOnly(t *testing.T) {
	for _, name := range []string{"homeassistant", "finance", "zoo", "bambuddy-local"} {
		if _, ok := PersonalClaudeOptions().UserMcpServers[name]; !ok {
			t.Errorf("personal options missing MCP server %q", name)
		}
	}
	for name, opts := range map[string]claude.Options{
		"desktop and work": ClaudeOptions(),
		"coder":            CoderClaudeOptions(),
	} {
		if len(opts.UserMcpServers) != 0 {
			t.Errorf("%s options should carry no MCP servers, got %v", name, opts.UserMcpServers)
		}
	}
}

func TestCoderClaudeOptionsAreRemote(t *testing.T) {
	opts := CoderClaudeOptions()
	if !opts.Remote {
		t.Error("expected Remote")
	}
	if opts.DisableClaudeAiConnectors || len(opts.GlobalConfig) > 0 || len(opts.SandboxAllowWrite) > 0 || len(opts.SandboxAllowedDomains) > 0 {
		t.Error("expected no connector, global config or sandbox settings")
	}
	for _, c := range opts.AllowedBashCommands {
		if strings.HasPrefix(c, "brew ") {
			t.Errorf("unexpected macOS-only command %q", c)
		}
	}
	if !slices.Contains(opts.DeniedBashCommands, "aws:*") {
		t.Error("expected the laptop deny rules to carry over")
	}
}

func TestCoderClaudeOptionsLeaveLaptopOptionsAlone(t *testing.T) {
	CoderClaudeOptions()
	opts := ClaudeOptions()
	if _, ok := opts.Marketplaces["claude-plugins-official"]; ok {
		t.Error("laptop options should get claude-plugins-official from the golang language, not data")
	}
	if !slices.Contains(opts.AllowedBashCommands, "brew --prefix:*") {
		t.Error("laptop options lost brew --prefix")
	}
}

func TestClaudeOptionsManageGlobalClaudeMD(t *testing.T) {
	for name, opts := range map[string]string{
		"default":  ClaudeOptions().ClaudeMD,
		"personal": PersonalClaudeOptions().ClaudeMD,
	} {
		if opts != claudeMD {
			t.Errorf("%s: expected the embedded CLAUDE.md", name)
		}
	}
}
