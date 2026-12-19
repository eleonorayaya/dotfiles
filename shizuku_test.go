package shizuku

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/eleonorayaya/shizuku/app"
)

type fakeProgram struct {
	name string
	tag  string
}

func (f fakeProgram) Name() string { return f.name }

func programNames(p Profile) []string {
	out := []string{}
	for _, prog := range p.Programs {
		out = append(out, prog.Name())
	}
	return out
}

func newTestBuilder(profile string) *Builder {
	return New(
		WithProfileName(profile),
		WithPrograms(fakeProgram{name: "git"}, fakeProgram{name: "notion", tag: "base"}),
		WithProfile("desktop",
			WithPrograms(fakeProgram{name: "kitty"}),
		),
		WithProfile("work",
			Extends("desktop"),
			WithPrograms(fakeProgram{name: "k9s"}, fakeProgram{name: "notion", tag: "work"}),
		),
		WithProfile("loop-a", Extends("loop-b")),
		WithProfile("loop-b", Extends("loop-a")),
		WithProfile("orphan", Extends("missing")),
	)
}

func TestActiveProfile_BaseWhenUnset(t *testing.T) {
	p, err := newTestBuilder("").activeProfile()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := strings.Join(programNames(p), ","); got != "git,notion" {
		t.Errorf("got %q", got)
	}
}

func TestActiveProfile_SingleLayer(t *testing.T) {
	p, err := newTestBuilder("desktop").activeProfile()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := strings.Join(programNames(p), ","); got != "git,notion,kitty" {
		t.Errorf("got %q", got)
	}
}

func TestActiveProfile_ExtendsChain(t *testing.T) {
	p, err := newTestBuilder("work").activeProfile()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := strings.Join(programNames(p), ","); got != "git,notion,kitty,k9s" {
		t.Errorf("got %q", got)
	}
}

func TestActiveProfile_LaterLayerOverridesByName(t *testing.T) {
	p, err := newTestBuilder("work").activeProfile()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	found := false
	for _, prog := range p.Programs {
		if prog.Name() != "notion" {
			continue
		}
		found = true
		if tag := prog.(fakeProgram).tag; tag != "work" {
			t.Errorf("notion not overridden, tag=%q", tag)
		}
	}
	if !found {
		t.Fatal("notion missing from merged profile")
	}
}

func TestActiveProfile_UnknownProfile(t *testing.T) {
	_, err := newTestBuilder("nope").activeProfile()
	if err == nil {
		t.Fatal("expected error for unknown profile")
	}
	if !strings.Contains(err.Error(), `"nope"`) {
		t.Errorf("error does not name missing profile: %v", err)
	}
	if !strings.Contains(err.Error(), "known: desktop, loop-a, loop-b, orphan, work") {
		t.Errorf("error does not list known profiles: %v", err)
	}
}

func TestActiveProfile_UnknownParent(t *testing.T) {
	_, err := newTestBuilder("orphan").activeProfile()
	if err == nil {
		t.Fatal("expected error for unknown parent profile")
	}
	if !strings.Contains(err.Error(), `"missing"`) {
		t.Errorf("error does not name missing parent: %v", err)
	}
}

func TestActiveProfile_Cycle(t *testing.T) {
	_, err := newTestBuilder("loop-a").activeProfile()
	if err == nil || !strings.Contains(err.Error(), "cycle") {
		t.Fatalf("expected cycle error, got %v", err)
	}
}

var _ app.Program = fakeProgram{}

type failingInstaller struct {
	name  string
	calls *[]string
}

func (f failingInstaller) Name() string { return f.name }

func (f failingInstaller) Install(ctx *app.Context) error {
	*f.calls = append(*f.calls, f.name)
	return fmt.Errorf("%s broke", f.name)
}

func TestInstall_ContinuesAndJoinsErrors(t *testing.T) {
	calls := []string{}
	b := New(
		WithOutDir(t.TempDir()),
		WithPrograms(failingInstaller{name: "a", calls: &calls}, failingInstaller{name: "b", calls: &calls}),
	)
	err := b.Install(context.Background())
	if err == nil {
		t.Fatal("expected error")
	}
	if strings.Join(calls, ",") != "a,b" {
		t.Errorf("expected both installers to run, got %v", calls)
	}
	if !strings.Contains(err.Error(), "a broke") || !strings.Contains(err.Error(), "b broke") {
		t.Errorf("expected both errors, got %v", err)
	}
}

func TestInstall_OnlyNamedApps(t *testing.T) {
	calls := []string{}
	b := New(
		WithOutDir(t.TempDir()),
		WithPrograms(failingInstaller{name: "a", calls: &calls}, failingInstaller{name: "b", calls: &calls}),
	)
	err := b.Install(context.Background(), "b")
	if err == nil || strings.Join(calls, ",") != "b" {
		t.Errorf("expected only b to run, got calls %v err %v", calls, err)
	}
}

func TestInstall_UnknownAppListsKnown(t *testing.T) {
	calls := []string{}
	b := New(
		WithOutDir(t.TempDir()),
		WithPrograms(failingInstaller{name: "a", calls: &calls}, failingInstaller{name: "b", calls: &calls}),
	)
	err := b.Install(context.Background(), "nope")
	if err == nil || !strings.Contains(err.Error(), "known apps: a, b") {
		t.Errorf("expected unknown-app error listing apps, got %v", err)
	}
	if len(calls) != 0 {
		t.Errorf("expected nothing to run, got %v", calls)
	}
}

type fakeShellProgram struct{ name, script string }

func (f fakeShellProgram) Name() string { return f.name }

func (f fakeShellProgram) AgentConfig() app.AgentConfig {
	return app.AgentConfig{ShellInitScripts: []string{f.script}}
}

type fakeContextualEnvAgent struct{ name string }

func (f fakeContextualEnvAgent) Name() string { return f.name }

func (f fakeContextualEnvAgent) Generate(*app.Context, app.AgentContext) (*app.GenerateResult, error) {
	return nil, nil
}

func (f fakeContextualEnvAgent) Sync(*app.Context, app.AgentContext) error { return nil }

func (f fakeContextualEnvAgent) Env(agents app.AgentContext) (*app.EnvSetup, error) {
	var scripts []string
	for _, ac := range agents.AgentConfigs {
		scripts = append(scripts, ac.ShellInitScripts...)
	}
	return &app.EnvSetup{InitScripts: scripts}, nil
}

func TestCollectEnvSetups_PassesAgentContextToContextualEnv(t *testing.T) {
	profile := Profile{
		Programs: []app.Program{fakeShellProgram{name: "fake", script: "eval init"}},
		Agents:   []app.Agent{fakeContextualEnvAgent{name: "claude"}},
	}
	setups, err := collectEnvSetups(profile)
	if err != nil {
		t.Fatal(err)
	}
	if len(setups) != 1 || len(setups[0].InitScripts) != 1 || setups[0].InitScripts[0] != "eval init" {
		t.Fatalf("setups = %+v", setups)
	}
}

type fakeCleaner struct {
	name string
	ran  *[]string
}

func (f fakeCleaner) Name() string { return f.name }

func (f fakeCleaner) Clean(ctx *app.Context) error {
	*f.ran = append(*f.ran, f.name)
	return nil
}

func TestClean_RunsOnlyCleaners(t *testing.T) {
	var ran []string
	b := New(
		WithOutDir(t.TempDir()),
		WithPrograms(fakeProgram{name: "git"}, fakeCleaner{name: "a", ran: &ran}, fakeCleaner{name: "b", ran: &ran}),
	)
	if err := b.Clean(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(ran, ","); got != "a,b" {
		t.Errorf("ran = %q, want a,b", got)
	}

	ran = nil
	if err := b.Clean(context.Background(), "b"); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(ran, ","); got != "b" {
		t.Errorf("ran = %q, want b", got)
	}
}
