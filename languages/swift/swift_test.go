package swift

import (
	"slices"
	"testing"
)

func TestAgentConfigDeclaresLspPluginAndMarketplace(t *testing.T) {
	cfg := New().AgentConfig()

	if !slices.Contains(cfg.Plugins, "swift-lsp@claude-plugins-official") {
		t.Errorf("Plugins = %v, want swift-lsp@claude-plugins-official", cfg.Plugins)
	}
	if got := cfg.Marketplaces["claude-plugins-official"].Repo; got != "anthropics/claude-plugins-official" {
		t.Errorf("claude-plugins-official repo = %q", got)
	}
}
