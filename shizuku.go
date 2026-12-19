package shizuku

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/eleonorayaya/shizuku/app"
	"github.com/eleonorayaya/shizuku/pkg"
	"github.com/eleonorayaya/shizuku/styles"
)

type Options struct {
	OutDir  string
	Profile string
	Verbose bool
}

type Profile struct {
	Extends   string
	Languages []app.Language
	Programs  []app.Program
	Agents    []app.Agent
}

type Builder struct {
	opts     Options
	styles   styles.Styles
	base     Profile
	profiles map[string]*Profile
	target   *Profile
}

type Option func(*Builder)

func WithOutDir(dir string) Option {
	return func(b *Builder) { b.opts.OutDir = dir }
}

func WithVerbose(v bool) Option {
	return func(b *Builder) { b.opts.Verbose = v }
}

func WithProfileName(name string) Option {
	return func(b *Builder) { b.opts.Profile = name }
}

func WithStyles(s styles.Styles) Option {
	return func(b *Builder) { b.styles = s }
}

func WithLanguages(langs ...app.Language) Option {
	return func(b *Builder) {
		b.target.Languages = append(b.target.Languages, langs...)
	}
}

func WithPrograms(progs ...app.Program) Option {
	return func(b *Builder) {
		b.target.Programs = append(b.target.Programs, progs...)
	}
}

func WithAgents(agents ...app.Agent) Option {
	return func(b *Builder) {
		b.target.Agents = append(b.target.Agents, agents...)
	}
}

func Extends(name string) Option {
	return func(b *Builder) {
		b.target.Extends = name
	}
}

func WithProfile(name string, opts ...Option) Option {
	return func(b *Builder) {
		p, ok := b.profiles[name]
		if !ok {
			p = &Profile{}
			b.profiles[name] = p
		}
		prev := b.target
		b.target = p
		for _, opt := range opts {
			opt(b)
		}
		b.target = prev
	}
}

func New(opts ...Option) *Builder {
	b := &Builder{
		styles:   styles.New(),
		profiles: map[string]*Profile{},
	}
	b.target = &b.base
	for _, opt := range opts {
		opt(b)
	}
	return b
}

func mergeNamed[T app.Named](base, overlay []T) []T {
	idx := map[string]int{}
	out := make([]T, 0, len(base)+len(overlay))
	for _, a := range base {
		idx[a.Name()] = len(out)
		out = append(out, a)
	}
	for _, a := range overlay {
		if i, ok := idx[a.Name()]; ok {
			out[i] = a
		} else {
			idx[a.Name()] = len(out)
			out = append(out, a)
		}
	}
	return out
}

func (b *Builder) activeProfile() (Profile, error) {
	if b.opts.Profile == "" {
		return b.base, nil
	}

	chain := []*Profile{}
	seen := map[string]bool{}
	for name := b.opts.Profile; name != ""; {
		if seen[name] {
			return Profile{}, fmt.Errorf("profile cycle detected at %q", name)
		}
		seen[name] = true
		p, ok := b.profiles[name]
		if !ok {
			return Profile{}, fmt.Errorf("unknown profile %q (known: %s)", name, strings.Join(b.profileNames(), ", "))
		}
		chain = append(chain, p)
		name = p.Extends
	}

	out := b.base
	for i := len(chain) - 1; i >= 0; i-- {
		out = Profile{
			Languages: mergeNamed(out.Languages, chain[i].Languages),
			Programs:  mergeNamed(out.Programs, chain[i].Programs),
			Agents:    mergeNamed(out.Agents, chain[i].Agents),
		}
	}
	return out, nil
}

func (b *Builder) profileNames() []string {
	names := make([]string, 0, len(b.profiles))
	for name := range b.profiles {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func (b *Builder) makeContext(outDir string) *app.Context {
	return &app.Context{
		OutDir:  outDir,
		Profile: b.opts.Profile,
		Styles:  b.styles,
	}
}

func (b *Builder) resolveOutDir() (string, error) {
	outDir := b.opts.OutDir
	if outDir == "" {
		outDir = path.Join("out", fmt.Sprintf("%v", time.Now().Unix()))
	}
	if err := os.MkdirAll(outDir, os.ModePerm); err != nil {
		return "", fmt.Errorf("error creating output dir: %w", err)
	}
	return outDir, nil
}

func collectAgentContext(profile Profile) app.AgentContext {
	providers := []app.AgentConfigProvider{}
	for _, l := range profile.Languages {
		if p, ok := l.(app.AgentConfigProvider); ok {
			providers = append(providers, p)
		}
	}
	for _, p := range profile.Programs {
		if pv, ok := p.(app.AgentConfigProvider); ok {
			providers = append(providers, pv)
		}
	}
	return app.CollectAgentConfigs(providers)
}

func collectEnvSetups(profile Profile) ([]*app.EnvSetup, error) {
	envSetups := []*app.EnvSetup{}
	agentContext := collectAgentContext(profile)
	collect := func(named app.Named) error {
		var envSetup *app.EnvSetup
		var err error
		switch provider := named.(type) {
		case app.ContextualEnvProvider:
			envSetup, err = provider.Env(agentContext)
		case app.EnvProvider:
			envSetup, err = provider.Env()
		default:
			return nil
		}
		if err != nil {
			return fmt.Errorf("failed to get env setup for %s: %w", named.Name(), err)
		}
		if envSetup != nil {
			envSetups = append(envSetups, envSetup)
		}
		return nil
	}
	for _, l := range profile.Languages {
		if err := collect(l); err != nil {
			return nil, err
		}
	}
	for _, p := range profile.Programs {
		if err := collect(p); err != nil {
			return nil, err
		}
	}
	for _, a := range profile.Agents {
		if err := collect(a); err != nil {
			return nil, err
		}
	}
	return envSetups, nil
}

func (b *Builder) Sync(ctx context.Context) error {
	outDir, err := b.resolveOutDir()
	if err != nil {
		return err
	}
	appCtx := b.makeContext(outDir)
	profile, err := b.activeProfile()
	if err != nil {
		return err
	}

	for _, p := range profile.Programs {
		if err := syncProgram(p, appCtx); err != nil {
			return err
		}
	}

	agentCtx := collectAgentContext(profile)
	for _, a := range profile.Agents {
		slog.Info("app syncing", "appName", a.Name())
		if err := a.Sync(appCtx, agentCtx); err != nil {
			return fmt.Errorf("could not sync %s: %w", a.Name(), err)
		}
		slog.Info("app synced", "appName", a.Name())
	}

	return b.syncEnv(profile, outDir)
}

func syncProgram(p app.Program, ctx *app.Context) error {
	syncer, ok := p.(app.FileSyncer)
	if !ok {
		return nil
	}
	slog.Info("app syncing", "appName", p.Name())
	if err := syncer.Sync(ctx); err != nil {
		return fmt.Errorf("could not sync %s: %w", p.Name(), err)
	}
	slog.Info("app synced", "appName", p.Name())
	return nil
}

func (b *Builder) syncEnv(profile Profile, outDir string) error {
	envSetups, err := collectEnvSetups(profile)
	if err != nil {
		return err
	}

	envFileMap, err := app.GenerateEnvFiles(envSetups, outDir)
	if err != nil {
		return fmt.Errorf("failed to generate env files: %w", err)
	}

	if err := app.SyncAppFiles(envFileMap, "~/.config/shizuku/"); err != nil {
		return fmt.Errorf("failed to sync env files: %w", err)
	}

	return nil
}

type DiffResult struct {
	Name    string
	Changed []string
	FileMap map[string]string
}

type DiffReport struct {
	Results      []DiffResult
	TotalChanged int
	OutDir       string
}

func (b *Builder) Diff(ctx context.Context) (*DiffReport, error) {
	outDir, err := b.resolveOutDir()
	if err != nil {
		return nil, err
	}
	appCtx := b.makeContext(outDir)
	profile, err := b.activeProfile()
	if err != nil {
		return nil, err
	}

	var results []DiffResult

	for _, p := range profile.Programs {
		generator, ok := p.(app.FileGenerator)
		if !ok {
			continue
		}
		slog.Debug("generating files for diff", "appName", p.Name())
		result, err := generator.Generate(appCtx)
		if err != nil {
			return nil, fmt.Errorf("could not generate %s: %w", p.Name(), err)
		}
		changed, err := app.DiffAppFiles(result)
		if err != nil {
			return nil, fmt.Errorf("could not diff %s: %w", p.Name(), err)
		}
		if len(changed) > 0 {
			sort.Strings(changed)
			results = append(results, DiffResult{Name: p.Name(), Changed: changed, FileMap: result.FileMap})
		}
	}

	agentCtx := collectAgentContext(profile)
	for _, a := range profile.Agents {
		slog.Debug("generating files for diff", "appName", a.Name())
		result, err := a.Generate(appCtx, agentCtx)
		if err != nil {
			return nil, fmt.Errorf("could not generate %s: %w", a.Name(), err)
		}
		changed, err := app.DiffAppFiles(result)
		if err != nil {
			return nil, fmt.Errorf("could not diff %s: %w", a.Name(), err)
		}
		if len(changed) > 0 {
			sort.Strings(changed)
			results = append(results, DiffResult{Name: a.Name(), Changed: changed, FileMap: result.FileMap})
		}
	}

	envResult, envChanged, err := b.diffEnv(profile, outDir)
	if err != nil {
		return nil, err
	}
	if len(envChanged) > 0 {
		results = append(results, DiffResult{Name: "shizuku (env)", Changed: envChanged, FileMap: envResult.FileMap})
	}

	total := 0
	for _, r := range results {
		total += len(r.Changed)
	}

	return &DiffReport{Results: results, TotalChanged: total, OutDir: outDir}, nil
}

func (b *Builder) diffEnv(profile Profile, outDir string) (*app.GenerateResult, []string, error) {
	envSetups, err := collectEnvSetups(profile)
	if err != nil {
		return nil, nil, err
	}

	envFileMap, err := app.GenerateEnvFiles(envSetups, outDir)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to generate env files: %w", err)
	}

	envResult := &app.GenerateResult{
		FileMap: envFileMap,
		DestDir: "~/.config/shizuku/",
	}
	envChanged, err := app.DiffAppFiles(envResult)
	if err != nil {
		return nil, nil, fmt.Errorf("could not diff env file: %w", err)
	}

	return envResult, envChanged, nil
}

func installStep(named app.Named, appCtx *app.Context) func() error {
	if installer, ok := named.(app.Installer); ok {
		return func() error { return installer.Install(appCtx) }
	}
	return nil
}

func cleanStep(named app.Named, appCtx *app.Context) func() error {
	if cleaner, ok := named.(app.Cleaner); ok {
		return func() error { return cleaner.Clean(appCtx) }
	}
	return nil
}

func (b *Builder) Install(ctx context.Context, only ...string) error {
	return b.runApps("install", only, installStep)
}

func (b *Builder) Clean(ctx context.Context, only ...string) error {
	return b.runApps("clean", only, cleanStep)
}

func (b *Builder) Upgrade(ctx context.Context, only ...string) error {
	if err := pkg.SetUpgrade(true); err != nil {
		return fmt.Errorf("failed to enable upgrade mode: %w", err)
	}
	defer pkg.SetUpgrade(false)
	return b.runApps("upgrade", only, installStep)
}

func (b *Builder) runApps(verb string, only []string, step func(app.Named, *app.Context) func() error) error {
	outDir, err := b.resolveOutDir()
	if err != nil {
		return err
	}
	appCtx := b.makeContext(outDir)
	profile, err := b.activeProfile()
	if err != nil {
		return err
	}

	if len(only) > 0 {
		statuses, err := b.List()
		if err != nil {
			return err
		}
		var known []string
		for _, s := range statuses {
			known = append(known, s.Name)
		}
		for _, name := range only {
			if !slices.Contains(known, name) {
				return fmt.Errorf("unknown app %q; known apps: %s", name, strings.Join(known, ", "))
			}
		}
	}

	install := func(named app.Named) error {
		if len(only) > 0 && !slices.Contains(only, named.Name()) {
			return nil
		}
		run := step(named, appCtx)
		if run == nil {
			return nil
		}
		slog.Info("running "+verb, "appName", named.Name())
		if err := run(); err != nil {
			return fmt.Errorf("failed to %s %s: %w", verb, named.Name(), err)
		}
		slog.Info(verb+" complete", "appName", named.Name())
		return nil
	}

	var errs []error
	for _, l := range profile.Languages {
		if err := install(l); err != nil {
			slog.Error(verb+" failed", "appName", l.Name(), "err", err)
			errs = append(errs, err)
		}
	}
	for _, p := range profile.Programs {
		if err := install(p); err != nil {
			slog.Error(verb+" failed", "appName", p.Name(), "err", err)
			errs = append(errs, err)
		}
	}
	for _, a := range profile.Agents {
		if err := install(a); err != nil {
			slog.Error(verb+" failed", "appName", a.Name(), "err", err)
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

type AppStatus struct {
	Name     string
	Category string
}

func (b *Builder) List() ([]AppStatus, error) {
	profile, err := b.activeProfile()
	if err != nil {
		return nil, err
	}
	statuses := make([]AppStatus, 0, len(profile.Languages)+len(profile.Programs)+len(profile.Agents))
	for _, l := range profile.Languages {
		statuses = append(statuses, AppStatus{Name: l.Name(), Category: "language"})
	}
	for _, p := range profile.Programs {
		statuses = append(statuses, AppStatus{Name: p.Name(), Category: "program"})
	}
	for _, a := range profile.Agents {
		statuses = append(statuses, AppStatus{Name: a.Name(), Category: "agent"})
	}
	return statuses, nil
}
