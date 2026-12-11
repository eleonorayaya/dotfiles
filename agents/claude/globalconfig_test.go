package claude

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/eleonorayaya/shizuku/util"
)

func countingRename(t *testing.T) *int {
	t.Helper()
	count := 0
	orig := renameFile
	renameFile = func(oldpath, newpath string) error {
		count++
		return orig(oldpath, newpath)
	}
	t.Cleanup(func() { renameFile = orig })
	return &count
}

func assertPerm0600(t *testing.T, path string) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("expected 0600, got %v", info.Mode().Perm())
	}
}

func TestSyncGlobalConfigMergesValuesKeepingOtherKeys(t *testing.T) {
	path := filepath.Join(t.TempDir(), "claude.json")
	if err := os.WriteFile(path, []byte(`{"numStartups": 3, "leftArrowOpensAgents": true}`), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := syncGlobalConfig(path, map[string]any{"leftArrowOpensAgents": false}, nil); err != nil {
		t.Fatal(err)
	}

	cfg, err := util.ReadJSONMap(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg["leftArrowOpensAgents"] != false {
		t.Errorf("expected leftArrowOpensAgents false, got %v", cfg["leftArrowOpensAgents"])
	}
	if cfg["numStartups"] != float64(3) {
		t.Errorf("expected other keys kept, got %v", cfg["numStartups"])
	}
	assertPerm0600(t, path)
}

func TestSyncGlobalConfigAppliesBothChangesInOneWrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "claude.json")
	seed := `{"numStartups": 3, "leftArrowOpensAgents": true, "mcpServers": {"keep": {"type": "stdio"}}}`
	if err := os.WriteFile(path, []byte(seed), 0o600); err != nil {
		t.Fatal(err)
	}
	renames := countingRename(t)
	add := map[string]map[string]any{"zoo": {"type": "stdio"}}

	if err := syncGlobalConfig(path, map[string]any{"leftArrowOpensAgents": false}, add); err != nil {
		t.Fatal(err)
	}

	if *renames != 1 {
		t.Errorf("expected 1 write, got %d", *renames)
	}
	cfg, err := util.ReadJSONMap(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg["leftArrowOpensAgents"] != false {
		t.Errorf("expected leftArrowOpensAgents false, got %v", cfg["leftArrowOpensAgents"])
	}
	servers, _ := cfg["mcpServers"].(map[string]any)
	if _, ok := servers["zoo"]; !ok {
		t.Errorf("expected zoo added, got %v", servers)
	}
	if _, ok := servers["keep"]; !ok {
		t.Errorf("expected keep kept, got %v", servers)
	}
	assertPerm0600(t, path)
}

func TestSyncGlobalConfigLeavesUnchangedFileAlone(t *testing.T) {
	cases := map[string]struct {
		seed   string
		values map[string]any
		add    map[string]map[string]any
	}{
		"value already set":  {seed: `{"leftArrowOpensAgents":false}`, values: map[string]any{"leftArrowOpensAgents": false}},
		"server already set": {seed: `{"mcpServers":{"zoo":{"type":"stdio"}}}`, add: map[string]map[string]any{"zoo": {"type": "stdio"}}},
		"nothing to do":      {seed: `{"mcpServers":{"zoo":{}}}`},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "claude.json")
			if err := os.WriteFile(path, []byte(tc.seed), 0o600); err != nil {
				t.Fatal(err)
			}
			renames := countingRename(t)

			if err := syncGlobalConfig(path, tc.values, tc.add); err != nil {
				t.Fatal(err)
			}

			if *renames != 0 {
				t.Errorf("expected no write, got %d", *renames)
			}
			got, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tc.seed {
				t.Errorf("expected file untouched, got %s", got)
			}
		})
	}
}

func TestSyncGlobalConfigMissingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "claude.json")

	if err := syncGlobalConfig(path, nil, nil); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("expected no file created, got %v", err)
	}
}

func TestSyncGlobalConfigMissingFileWithValuesCreatesIt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "claude.json")

	if err := syncGlobalConfig(path, map[string]any{"leftArrowOpensAgents": false}, nil); err != nil {
		t.Fatal(err)
	}

	cfg, err := util.ReadJSONMap(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg["leftArrowOpensAgents"] != false {
		t.Errorf("expected leftArrowOpensAgents false, got %v", cfg)
	}
	if _, ok := cfg["mcpServers"]; ok {
		t.Errorf("expected no mcpServers key added, got %v", cfg)
	}
	assertPerm0600(t, path)
}

func TestSyncGlobalConfigAddsMcpServers(t *testing.T) {
	path := filepath.Join(t.TempDir(), "claude.json")
	if err := os.WriteFile(path, []byte(`{"numStartups": 3}`), 0o600); err != nil {
		t.Fatal(err)
	}
	add := map[string]map[string]any{
		"kubernetes": {"type": "stdio", "command": "kubernetes-mcp-server", "args": []string{"--config", "/c.toml"}},
	}

	if err := syncGlobalConfig(path, nil, add); err != nil {
		t.Fatal(err)
	}

	cfg, err := util.ReadJSONMap(path)
	if err != nil {
		t.Fatal(err)
	}
	servers, _ := cfg["mcpServers"].(map[string]any)
	server, _ := servers["kubernetes"].(map[string]any)
	if server["command"] != "kubernetes-mcp-server" {
		t.Errorf("expected kubernetes server added, got %v", servers)
	}
	if cfg["numStartups"] != float64(3) {
		t.Errorf("expected other keys kept, got %v", cfg["numStartups"])
	}

	renames := countingRename(t)
	if err := syncGlobalConfig(path, nil, add); err != nil {
		t.Fatal(err)
	}
	if *renames != 0 {
		t.Errorf("expected no write when server is unchanged, got %d", *renames)
	}
}

func TestSyncGlobalConfigTrustsDirectoriesKeepingProjects(t *testing.T) {
	path := filepath.Join(t.TempDir(), "claude.json")
	seed := `{"projects": {"/a": {"allowedTools": ["x"], "hasTrustDialogAccepted": false}, "/b": {"hasTrustDialogAccepted": true}}}`
	if err := os.WriteFile(path, []byte(seed), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := syncGlobalConfig(path, nil, nil, "/a", "/c"); err != nil {
		t.Fatal(err)
	}

	cfg, err := util.ReadJSONMap(path)
	if err != nil {
		t.Fatal(err)
	}
	projects := cfg["projects"].(map[string]any)
	a := projects["/a"].(map[string]any)
	if a["hasTrustDialogAccepted"] != true || a["allowedTools"] == nil {
		t.Errorf("expected /a trusted with other keys kept, got %v", a)
	}
	if projects["/b"].(map[string]any)["hasTrustDialogAccepted"] != true {
		t.Errorf("expected /b kept, got %v", projects["/b"])
	}
	if projects["/c"].(map[string]any)["hasTrustDialogAccepted"] != true {
		t.Errorf("expected /c trusted, got %v", projects["/c"])
	}
}

func TestSyncGlobalConfigSkipsWriteWhenDirectoriesAlreadyTrusted(t *testing.T) {
	path := filepath.Join(t.TempDir(), "claude.json")
	if err := os.WriteFile(path, []byte(`{"projects": {"/a": {"hasTrustDialogAccepted": true}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	count := countingRename(t)

	if err := syncGlobalConfig(path, nil, nil, "/a"); err != nil {
		t.Fatal(err)
	}
	if *count != 0 {
		t.Errorf("expected no write, got %d", *count)
	}
}
