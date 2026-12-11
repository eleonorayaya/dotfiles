package claude

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"

	"github.com/eleonorayaya/shizuku/util"
)

const globalConfigPath = "~/.claude.json"

var renameFile = os.Rename

func syncGlobalConfig(path string, values map[string]any, addServers map[string]map[string]any, trustedDirs ...string) error {
	if len(values) == 0 && len(addServers) == 0 && len(trustedDirs) == 0 {
		return nil
	}

	cfg, err := util.ReadJSONMap(path)
	if err != nil {
		return fmt.Errorf("failed to read global config: %w", err)
	}

	changed := false
	for key, value := range values {
		if !reflect.DeepEqual(cfg[key], value) {
			cfg[key] = value
			changed = true
		}
	}

	servers, _ := cfg["mcpServers"].(map[string]any)
	if len(addServers) > 0 && servers == nil {
		servers = map[string]any{}
		cfg["mcpServers"] = servers
	}
	for name, def := range addServers {
		normalized, err := normalizeJSON(def)
		if err != nil {
			return fmt.Errorf("failed to normalize MCP server %s: %w", name, err)
		}
		if !reflect.DeepEqual(servers[name], normalized) {
			servers[name] = normalized
			changed = true
		}
	}

	trusted, err := trustDirectories(cfg, trustedDirs)
	if err != nil {
		return err
	}
	changed = changed || trusted

	if !changed {
		return nil
	}

	return writeGlobalConfig(path, cfg)
}

func trustDirectories(cfg map[string]any, dirs []string) (bool, error) {
	if len(dirs) == 0 {
		return false, nil
	}

	projects, _ := cfg["projects"].(map[string]any)
	if projects == nil {
		projects = map[string]any{}
	}

	changed := false
	for _, dir := range dirs {
		path, err := util.NormalizeFilePath(dir)
		if err != nil {
			return false, fmt.Errorf("failed to normalize trusted directory %s: %w", dir, err)
		}
		project, _ := projects[path].(map[string]any)
		if project == nil {
			project = map[string]any{}
		}
		if project["hasTrustDialogAccepted"] == true {
			continue
		}
		project["hasTrustDialogAccepted"] = true
		projects[path] = project
		changed = true
	}

	if changed {
		cfg["projects"] = projects
	}
	return changed, nil
}

func normalizeJSON(v any) (any, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal: %w", err)
	}
	var out any
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("failed to unmarshal: %w", err)
	}
	return out, nil
}

func writeGlobalConfig(path string, cfg map[string]any) error {
	normalized, err := util.NormalizeFilePath(path)
	if err != nil {
		return fmt.Errorf("failed to normalize global config path: %w", err)
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal global config: %w", err)
	}

	tmp := normalized + ".shizuku-tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o600); err != nil {
		return fmt.Errorf("failed to write global config: %w", err)
	}
	if err := renameFile(tmp, normalized); err != nil {
		return fmt.Errorf("failed to replace global config: %w", err)
	}
	return nil
}
