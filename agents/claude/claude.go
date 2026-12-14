package claude

import (
	"embed"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"

	"github.com/eleonorayaya/shizuku/app"
	"github.com/eleonorayaya/shizuku/styles"
	"github.com/eleonorayaya/shizuku/util"
)

//go:embed all:contents
var contents embed.FS

type AutoModeOptions struct {
	Environment []string
	Allow       []string
	SoftDeny    []string
	HardDeny    []string
}

type Options struct {
	AutoMode                  AutoModeOptions
	Marketplaces              map[string]app.Marketplace
	AlwaysOnPlugins           []string
	DefaultOffPlugins         []string
	Mods                      []app.Mod
	DisabledMcpJsonServers    []string
	DisableClaudeAiConnectors bool
	Env                       map[string]string
	StatusLine                map[string]any
	RemoveStatusLine          bool
	SandboxAllowedDomains     []string
	SandboxAllowRead          []string
	SandboxAllowWrite         []string
	SandboxExcludedCommands   []string
	AllowedBashCommands       []string
	AllowedToolPermissions    []string
	DeniedBashCommands        []string
	DefaultMode               string
	AdvisorModel              string
	SkillOverrides            map[string]string
	GlobalConfig              map[string]any
	UserMcpServers            map[string]map[string]any
	TrustedDirectories        []string
	AutoCompactEnabled        *bool
	AutoCompactPercent        int
	ClaudeMD                  string
	Remote                    bool
}

type App struct {
	opts Options
}

func New(opts Options) *App {
	return &App{opts: opts}
}

func (a *App) Name() string {
	return "claude"
}

const secretsEnvSource = `if [ -f "$HOME/.config/shizuku/secrets.env" ]; then set -a; . "$HOME/.config/shizuku/secrets.env"; set +a; fi`

func (a *App) Env(agents app.AgentContext) (*app.EnvSetup, error) {
	sources := make([][]string, 0, len(agents.AgentConfigs))
	for _, ac := range agents.AgentConfigs {
		sources = append(sources, ac.ShellInitScripts)
	}
	return &app.EnvSetup{
		ZshenvScripts: []string{secretsEnvSource},
		InitScripts:   util.DedupeStrings(sources...),
	}, nil
}

func (a *App) Generate(ctx *app.Context, agents app.AgentContext) (*app.GenerateResult, error) {
	fileMap, err := app.GenerateAppFiles("claude", contents, nil, ctx.OutDir)
	if err != nil {
		return nil, fmt.Errorf("failed to generate app files: %w", err)
	}

	mergedPath, err := a.mergeSettings(ctx.OutDir, ctx.Styles.Theme, agents)
	if err != nil {
		return nil, fmt.Errorf("failed to merge settings: %w", err)
	}
	fileMap["settings.json"] = mergedPath

	if a.opts.ClaudeMD != "" {
		claudeMDPath := filepath.Join(ctx.OutDir, "claude", "CLAUDE.md")
		if err := os.WriteFile(claudeMDPath, []byte(a.opts.ClaudeMD), 0o644); err != nil {
			return nil, fmt.Errorf("failed to write CLAUDE.md: %w", err)
		}
		fileMap["CLAUDE.md"] = claudeMDPath
	}

	if ctx.Styles.Theme.Name != "" {
		themeFile, themePath, err := writeClaudeTheme(ctx.OutDir, ctx.Styles.Theme)
		if err != nil {
			return nil, fmt.Errorf("failed to generate theme: %w", err)
		}
		fileMap[themeFile] = themePath
	}

	return &app.GenerateResult{
		FileMap: fileMap,
		DestDir: "~/.claude/",
	}, nil
}

func (a *App) Sync(ctx *app.Context, agents app.AgentContext) error {
	result, err := a.Generate(ctx, agents)
	if err != nil {
		return err
	}

	if err := app.SyncAppFiles(result.FileMap, result.DestDir); err != nil {
		return fmt.Errorf("failed to sync app files: %w", err)
	}

	if a.opts.Remote {
		return nil
	}

	if err := syncGlobalConfig(globalConfigPath, a.globalConfig(), a.collectUserMcpServers(agents), a.opts.TrustedDirectories...); err != nil {
		return fmt.Errorf("failed to sync global config: %w", err)
	}

	return nil
}

func mergeStringsIntoAnySlice(existing []any, additions []string) []any {
	seen := map[string]bool{}
	for _, entry := range existing {
		if s, ok := entry.(string); ok {
			seen[s] = true
		}
	}
	for _, s := range additions {
		if seen[s] {
			continue
		}
		seen[s] = true
		existing = append(existing, s)
	}
	return existing
}

var baselineAllowedToolPermissions = []string{
	"mcp__ide__getDiagnostics",
}

var baselineSandboxAllowWrite = []string{
	"~/.claude/plugins/cache",
}

func (a *App) alwaysOnPluginIDs() []string {
	modPlugins := make([]string, 0, len(a.opts.Mods))
	for _, m := range a.opts.Mods {
		modPlugins = append(modPlugins, m.PluginID())
	}
	return util.DedupeStrings(a.opts.AlwaysOnPlugins, modPlugins)
}

func (a *App) collectDefaultOffPlugins(agents app.AgentContext) []string {
	sources := [][]string{a.opts.DefaultOffPlugins}
	for _, ac := range agents.AgentConfigs {
		sources = append(sources, ac.DefaultOffPlugins)
	}
	enabled := a.collectPlugins(agents)
	return slices.DeleteFunc(util.DedupeStrings(sources...), func(p string) bool {
		return slices.Contains(enabled, p)
	})
}

func (a *App) collectPlugins(agents app.AgentContext) []string {
	sources := [][]string{a.alwaysOnPluginIDs()}
	for _, ac := range agents.AgentConfigs {
		sources = append(sources, ac.Plugins)
	}
	return util.DedupeStrings(sources...)
}

func (a *App) env() map[string]string {
	env := maps.Clone(a.opts.Env)
	if a.opts.AutoCompactPercent > 0 {
		if env == nil {
			env = map[string]string{}
		}
		env["CLAUDE_AUTOCOMPACT_PCT_OVERRIDE"] = strconv.Itoa(a.opts.AutoCompactPercent)
	}
	return env
}

func (a *App) globalConfig() map[string]any {
	cfg := maps.Clone(a.opts.GlobalConfig)
	if a.opts.AutoCompactEnabled != nil {
		if cfg == nil {
			cfg = map[string]any{}
		}
		cfg["autoCompactEnabled"] = *a.opts.AutoCompactEnabled
	}
	return cfg
}

func (a *App) collectUserMcpServers(agents app.AgentContext) map[string]map[string]any {
	servers := map[string]map[string]any{}
	maps.Copy(servers, a.opts.UserMcpServers)
	for _, ac := range agents.AgentConfigs {
		maps.Copy(servers, ac.UserMcpServers)
	}
	return servers
}

func (a *App) collectAllowedCommands(agents app.AgentContext) []string {
	bashSources := [][]string{a.opts.AllowedBashCommands}
	toolSources := [][]string{baselineAllowedToolPermissions, a.opts.AllowedToolPermissions}
	for _, ac := range agents.AgentConfigs {
		bashSources = append(bashSources, ac.AllowedBashCommands, ac.SafeBashCommands)
		toolSources = append(toolSources, ac.AllowedToolPermissions)
	}
	bashCmds := util.DedupeStrings(bashSources...)
	toolPerms := util.DedupeStrings(toolSources...)

	prefixes := collectBashPrefixes(agents)
	permissions := make([]string, 0, len(bashCmds)*(1+len(prefixes))+len(toolPerms))
	for _, cmd := range bashCmds {
		permissions = append(permissions, "Bash("+cmd+")")
		for _, p := range prefixes {
			permissions = append(permissions, "Bash("+p+" "+cmd+")")
		}
	}
	permissions = append(permissions, toolPerms...)
	return permissions
}

func (a *App) collectDeniedCommands() []string {
	cmds := util.DedupeStrings(a.opts.DeniedBashCommands)
	permissions := make([]string, 0, len(cmds))
	for _, cmd := range cmds {
		permissions = append(permissions, "Bash("+cmd+")")
	}
	return permissions
}

func collectBashPrefixes(agents app.AgentContext) []string {
	var raw []string
	for _, ac := range agents.AgentConfigs {
		if ac.BashCommandPrefix != "" {
			raw = append(raw, ac.BashCommandPrefix)
		}
	}
	return util.DedupeStrings(raw)
}

func (a *App) collectMarketplaces(agents app.AgentContext) map[string]app.Marketplace {
	merged := make(map[string]app.Marketplace, len(a.opts.Marketplaces))
	for name, m := range a.opts.Marketplaces {
		merged[name] = m
	}
	for _, mod := range a.opts.Mods {
		name := mod.MarketplaceName()
		if _, exists := merged[name]; exists {
			continue
		}
		merged[name] = app.Marketplace{Repo: mod.Repo, Path: mod.Path}
	}
	for _, ac := range agents.AgentConfigs {
		for name, m := range ac.Marketplaces {
			if _, exists := merged[name]; exists {
				continue
			}
			merged[name] = m
		}
	}
	return merged
}

func (a *App) collectDisabledMcpServers(agents app.AgentContext) []string {
	sources := [][]string{a.opts.DisabledMcpJsonServers}
	for _, ac := range agents.AgentConfigs {
		sources = append(sources, ac.DisabledMcpJsonServers)
	}
	return util.DedupeStrings(sources...)
}

func (a *App) collectSandboxDomains(agents app.AgentContext) []string {
	sources := [][]string{a.opts.SandboxAllowedDomains}
	for _, ac := range agents.AgentConfigs {
		sources = append(sources, ac.SandboxAllowedDomains)
	}
	return util.DedupeStrings(sources...)
}

func (a *App) collectSandboxRead(agents app.AgentContext) []string {
	sources := [][]string{a.opts.SandboxAllowRead}
	for _, ac := range agents.AgentConfigs {
		sources = append(sources, ac.SandboxAllowRead)
	}
	return util.DedupeStrings(sources...)
}

func (a *App) collectSandboxWrite(agents app.AgentContext) []string {
	sources := [][]string{baselineSandboxAllowWrite, a.opts.SandboxAllowWrite}
	for _, ac := range agents.AgentConfigs {
		sources = append(sources, ac.SandboxAllowWrite)
	}
	return util.DedupeStrings(sources...)
}

func (a *App) collectSandboxExcludedCommands(agents app.AgentContext) []string {
	sources := [][]string{a.opts.SandboxExcludedCommands}
	for _, ac := range agents.AgentConfigs {
		sources = append(sources, ac.SandboxExcludedCommands)
	}
	return util.DedupeStrings(sources...)
}

func (a *App) collectHooks(agents app.AgentContext) []app.Hook {
	hooks := []app.Hook{}
	for _, ac := range agents.AgentConfigs {
		hooks = append(hooks, ac.Hooks...)
	}
	return hooks
}

func mergeHooks(existing map[string]any, hooks []app.Hook) map[string]any {
	if existing == nil {
		existing = map[string]any{}
	}
	for _, h := range hooks {
		eventEntries, _ := existing[h.Event].([]any)
		matcherIdx := -1
		for i, entry := range eventEntries {
			entryMap, ok := entry.(map[string]any)
			if !ok {
				continue
			}
			if m, _ := entryMap["matcher"].(string); m == h.Matcher {
				matcherIdx = i
				break
			}
		}

		if matcherIdx == -1 {
			eventEntries = append(eventEntries, map[string]any{
				"matcher": h.Matcher,
				"hooks": []any{
					map[string]any{"type": "command", "command": h.Command},
				},
			})
			existing[h.Event] = eventEntries
			continue
		}

		entryMap, _ := eventEntries[matcherIdx].(map[string]any)
		commandHooks, _ := entryMap["hooks"].([]any)
		exists := false
		for _, ch := range commandHooks {
			chMap, ok := ch.(map[string]any)
			if !ok {
				continue
			}
			if cmd, _ := chMap["command"].(string); cmd == h.Command {
				exists = true
				break
			}
		}
		if !exists {
			commandHooks = append(commandHooks, map[string]any{"type": "command", "command": h.Command})
			entryMap["hooks"] = commandHooks
			eventEntries[matcherIdx] = entryMap
			existing[h.Event] = eventEntries
		}
	}
	return existing
}

func mergePluginConfigs(existing map[string]any, mods []app.Mod, theme styles.Theme) map[string]any {
	if existing == nil {
		existing = map[string]any{}
	}
	for _, m := range mods {
		resolved := m.ResolveOptions(theme)
		if len(resolved) == 0 {
			continue
		}
		id := m.PluginID()
		entry, _ := existing[id].(map[string]any)
		if entry == nil {
			entry = map[string]any{}
		}
		options, _ := entry["options"].(map[string]any)
		if options == nil {
			options = map[string]any{}
		}
		maps.Copy(options, resolved)
		entry["options"] = options
		existing[id] = entry
	}
	return existing
}

func (a *App) mergeSettings(outDir string, theme styles.Theme, agents app.AgentContext) (string, error) {
	settings, err := util.ReadJSONMap("~/.claude/settings.json")
	if err != nil {
		return "", fmt.Errorf("failed to read settings.json: %w", err)
	}

	plugins, _ := settings["enabledPlugins"].(map[string]any)
	if plugins == nil {
		plugins = map[string]any{}
	}

	for _, plugin := range a.collectDefaultOffPlugins(agents) {
		plugins[plugin] = false
	}
	for _, plugin := range a.collectPlugins(agents) {
		plugins[plugin] = true
	}
	settings["enabledPlugins"] = plugins

	pluginConfigs, _ := settings["pluginConfigs"].(map[string]any)
	if merged := mergePluginConfigs(pluginConfigs, a.opts.Mods, theme); len(merged) > 0 {
		settings["pluginConfigs"] = merged
	}

	permissions, _ := settings["permissions"].(map[string]any)
	if permissions == nil {
		permissions = map[string]any{}
	}

	allowRaw, _ := permissions["allow"].([]any)
	permissions["allow"] = mergeStringsIntoAnySlice(allowRaw, a.collectAllowedCommands(agents))

	denyRaw, _ := permissions["deny"].([]any)
	permissions["deny"] = mergeStringsIntoAnySlice(denyRaw, a.collectDeniedCommands())
	settings["permissions"] = permissions

	if opEnv := a.env(); len(opEnv) > 0 {
		env, _ := settings["env"].(map[string]any)
		if env == nil {
			env = map[string]any{}
		}
		for k, v := range opEnv {
			env[k] = v
		}
		settings["env"] = env
	}

	delete(settings, "defaultMode")
	if a.opts.DefaultMode != "" {
		permissions["defaultMode"] = a.opts.DefaultMode
	}
	if len(a.opts.SkillOverrides) > 0 {
		overrides, _ := settings["skillOverrides"].(map[string]any)
		if overrides == nil {
			overrides = map[string]any{}
		}
		for k, v := range a.opts.SkillOverrides {
			overrides[k] = v
		}
		settings["skillOverrides"] = overrides
	}
	if autoMode := mergeAutoMode(settings["autoMode"], a.opts.AutoMode); len(autoMode) > 0 {
		settings["autoMode"] = autoMode
	}
	if a.opts.AdvisorModel != "" {
		settings["advisorModel"] = a.opts.AdvisorModel
	}
	if a.opts.DisableClaudeAiConnectors {
		settings["disableClaudeAiConnectors"] = true
	} else if !a.opts.Remote {
		delete(settings, "disableClaudeAiConnectors")
	}
	if theme.Name != "" {
		settings["theme"] = themeSetting
	}
	if a.opts.RemoveStatusLine {
		delete(settings, "statusLine")
	} else if a.opts.StatusLine != nil {
		settings["statusLine"] = a.opts.StatusLine
	}

	knownMarketplaces, _ := settings["extraKnownMarketplaces"].(map[string]any)
	if knownMarketplaces == nil {
		knownMarketplaces = map[string]any{}
	}
	for name, src := range a.collectMarketplaces(agents) {
		source := map[string]any{
			"source": "github",
			"repo":   src.Repo,
		}
		if src.Path != "" {
			source["path"] = src.Path
		}
		if src.Ref != "" {
			source["ref"] = src.Ref
		}
		entry, _ := knownMarketplaces[name].(map[string]any)
		if entry == nil {
			entry = map[string]any{}
		}
		entry["source"] = source
		knownMarketplaces[name] = entry
	}
	settings["extraKnownMarketplaces"] = knownMarketplaces

	if disabledServers := a.collectDisabledMcpServers(agents); len(disabledServers) > 0 {
		disabledMcpRaw, _ := settings["disabledMcpjsonServers"].([]any)
		settings["disabledMcpjsonServers"] = mergeStringsIntoAnySlice(disabledMcpRaw, disabledServers)
	}

	if !a.opts.Remote {
		settings["sandbox"] = a.mergeSandbox(settings, agents)
	}

	hooks, _ := settings["hooks"].(map[string]any)
	settings["hooks"] = mergeHooks(hooks, a.collectHooks(agents))

	outPath := filepath.Join(outDir, "claude", "settings.json")
	if err := util.WriteJSONMap(outPath, settings); err != nil {
		return "", fmt.Errorf("failed to write merged settings: %w", err)
	}

	return outPath, nil
}

const autoModeDefaults = "$defaults"

func mergeAutoMode(existing any, rules AutoModeOptions) map[string]any {
	autoMode, _ := existing.(map[string]any)
	if autoMode == nil {
		autoMode = map[string]any{}
	}
	lists := map[string][]string{
		"environment": rules.Environment,
		"allow":       rules.Allow,
		"soft_deny":   rules.SoftDeny,
		"hard_deny":   rules.HardDeny,
	}
	for key, entries := range lists {
		if len(entries) == 0 {
			continue
		}
		current, _ := autoMode[key].([]any)
		merged := mergeStringsIntoAnySlice(current, entries)
		if !slices.Contains(merged, any(autoModeDefaults)) {
			merged = append([]any{autoModeDefaults}, merged...)
		}
		autoMode[key] = merged
	}
	return autoMode
}

func (a *App) mergeSandbox(settings map[string]any, agents app.AgentContext) map[string]any {
	sandbox, _ := settings["sandbox"].(map[string]any)
	if sandbox == nil {
		sandbox = map[string]any{}
	}
	sandbox["enabled"] = true
	sandbox["autoAllowBashIfSandboxed"] = true
	sandbox["enableWeakerNetworkIsolation"] = true

	network, _ := sandbox["network"].(map[string]any)
	if network == nil {
		network = map[string]any{}
	}
	network["allowAllUnixSockets"] = true
	network["allowLocalBinding"] = true

	allowedDomainsRaw, _ := network["allowedDomains"].([]any)
	if legacy, ok := network["allowedHosts"].([]any); ok {
		allowedDomainsRaw = append(allowedDomainsRaw, legacy...)
		delete(network, "allowedHosts")
	}
	network["allowedDomains"] = mergeStringsIntoAnySlice(allowedDomainsRaw, a.collectSandboxDomains(agents))
	sandbox["network"] = network

	filesystem, _ := sandbox["filesystem"].(map[string]any)
	if filesystem == nil {
		filesystem = map[string]any{}
	}
	if readPaths := a.collectSandboxRead(agents); len(readPaths) > 0 {
		allowReadRaw, _ := filesystem["allowRead"].([]any)
		filesystem["allowRead"] = mergeStringsIntoAnySlice(allowReadRaw, readPaths)
	}
	allowWriteRaw, _ := filesystem["allowWrite"].([]any)
	filesystem["allowWrite"] = mergeStringsIntoAnySlice(allowWriteRaw, a.collectSandboxWrite(agents))
	sandbox["filesystem"] = filesystem

	excludedRaw, _ := sandbox["excludedCommands"].([]any)
	sandbox["excludedCommands"] = mergeStringsIntoAnySlice(excludedRaw, a.collectSandboxExcludedCommands(agents))
	return sandbox
}
