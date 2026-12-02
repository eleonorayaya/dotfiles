package swift

import (
	"slices"
	"testing"
)

func TestAgentConfigDeclaresLspPluginAndMarketplace(t *testing.T) {
	cfg := New().AgentConfig()

	if !slices.Contains(cfg.DefaultOffPlugins, "swift-lsp@claude-plugins-official") {
		t.Errorf("DefaultOffPlugins = %v, want swift-lsp@claude-plugins-official", cfg.DefaultOffPlugins)
	}
	if got := cfg.Marketplaces["claude-plugins-official"].Repo; got != "anthropics/claude-plugins-official" {
		t.Errorf("claude-plugins-official repo = %q", got)
	}
}
