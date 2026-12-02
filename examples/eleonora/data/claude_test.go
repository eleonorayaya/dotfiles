package data

import (
	"slices"
	"strings"
	"testing"
)

func TestCoderClaudeOptionsRegisterAlwaysOnMarketplaces(t *testing.T) {
	opts := CoderClaudeOptions()
	for _, p := range opts.AlwaysOnPlugins {
		_, marketplace, ok := strings.Cut(p, "@")
		if !ok {
			t.Fatalf("plugin %q has no marketplace", p)
		}
		if _, ok := opts.Marketplaces[marketplace]; !ok {
			t.Errorf("marketplace %q for %s is not registered", marketplace, p)
		}
	}
}

func TestClaudeOptionsCarryUserMcpServers(t *testing.T) {
	for _, name := range []string{"homeassistant", "zoo", "bambuddy-local"} {
		if _, ok := ClaudeOptions().UserMcpServers[name]; !ok {
			t.Errorf("laptop options missing MCP server %q", name)
		}
		if _, ok := PersonalClaudeOptions().UserMcpServers[name]; !ok {
			t.Errorf("personal options missing MCP server %q", name)
		}
	}
	if len(CoderClaudeOptions().UserMcpServers) != 0 {
		t.Error("coder options should carry no MCP servers")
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
