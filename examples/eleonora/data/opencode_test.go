package data

import (
	"bytes"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/eleonorayaya/shizuku/agents/opencode"
	"github.com/eleonorayaya/shizuku/app"
	"github.com/eleonorayaya/shizuku/languages/golang"
	"github.com/eleonorayaya/shizuku/languages/swift"
	"github.com/eleonorayaya/shizuku/languages/typescript"
	"github.com/eleonorayaya/shizuku/programs/acli"
	"github.com/eleonorayaya/shizuku/programs/buildkite"
	"github.com/eleonorayaya/shizuku/programs/datadog"
	"github.com/eleonorayaya/shizuku/programs/git"
	"github.com/eleonorayaya/shizuku/programs/utena"
	"github.com/eleonorayaya/shizuku/styles"
	"github.com/eleonorayaya/shizuku/styles/themes"
)

func appsRegisteredInMainThatDeclareBashCommands() []app.AgentConfigProvider {
	return []app.AgentConfigProvider{
		golang.New(),
		typescript.New(),
		swift.New(),
		git.New(GitOptions()),
		acli.New(),
		buildkite.New(),
		datadog.New(),
		utena.New(utena.Options{}),
	}
}

func renderOpenCode(t *testing.T, opts opencode.Options) []byte {
	t.Helper()
	ctx := &app.Context{OutDir: t.TempDir(), Styles: styles.New(styles.WithTheme(themes.Sylveon))}
	result, err := opencode.New(opts).Generate(ctx, app.CollectAgentConfigs(appsRegisteredInMainThatDeclareBashCommands()))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	raw, err := os.ReadFile(result.FileMap["opencode.jsonc"])
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

type rule struct {
	pattern string
	action  string
}

func bashRules(t *testing.T, raw []byte) []rule {
	t.Helper()
	var top struct {
		Permission struct {
			Bash json.RawMessage `json:"bash"`
		} `json:"permission"`
	}
	if err := json.Unmarshal(raw, &top); err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(bytes.NewReader(top.Permission.Bash))
	if _, err := dec.Token(); err != nil {
		t.Fatal(err)
	}
	var rules []rule
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			t.Fatal(err)
		}
		var action string
		if err := dec.Decode(&action); err != nil {
			t.Fatal(err)
		}
		rules = append(rules, rule{key.(string), action})
	}
	return rules
}

func patterns(rules []rule, action string) []string {
	var out []string
	for _, r := range rules {
		if r.action == action {
			out = append(out, r.pattern)
		}
	}
	return out
}

func TestOpenCodeEffectiveBashRulesOverTheRealApps(t *testing.T) {
	rules := bashRules(t, renderOpenCode(t, OpenCodeOptions()))

	wantAllow := []string{
		"task build", "task test", "task lint", "task fmt",
		"git diff", "git diff --stat", "git diff --cached", "git diff --cached --stat", "git diff --name-only",
		"git show *", "gh pr diff *", "gh pr status *", "gh issue view *", "gh issue list *", "gh repo view *",
		"git --version *", "git status *", "git log *",
		"gh pr view *", "gh pr list *", "gh pr checks *", "gh run view *", "gh run list *",
		"acli --version *", "acli jira workitem search *", "acli jira workitem view *",
		"acli jira workitem attachment list *", "acli jira workitem comment list *",
		"acli jira workitem comment visibility *", "acli jira workitem link list *",
		"acli jira workitem link type *", "acli jira workitem watcher list *",
		"utena agent ls *", "utena agent wait *", "utena pane ls *", "utena pane capture *", "utena workspace ls *",
		"utena host ls *", "utena project ls *", "utena repo ls *", "utena work ls *",
		"utena agent send *", "utena work note *", "utena work tag *", "utena work close *", "utena work new *",
		"utena work take *", "utena work release *",
	}
	wantAsk := []string{
		"*",
		"swift *", "git add *", "git commit *", "git fetch *", "git pull *", "git push *", "git ls-remote *",
		"bk *", "pup auth refresh", "utena *",
		"*>*", "*--output*", "*--no-index*", "*--ext-diff*", "*--textconv*", "*--web*", "*--watch*", "gh * -w*",
	}
	if got := patterns(rules, "allow"); !slices.Equal(got, wantAllow) {
		t.Errorf("allow list changed, review it:\n got %q\nwant %q", got, wantAllow)
	}
	if got := patterns(rules, "ask"); !slices.Equal(got, wantAsk) {
		t.Errorf("ask list changed, review it:\n got %q\nwant %q", got, wantAsk)
	}
	if got := patterns(rules, "deny"); !slices.Equal(got, []string{"aws", "aws *"}) {
		t.Errorf("deny list %q", got)
	}
	if last := rules[len(rules)-1]; last.action != "deny" {
		t.Errorf("the last rule is %v, want a deny", last)
	}
	assertUtenaAskPrecedesItsAllows(t, rules)
	assertOnlyGuardsAndDeniesFollowTheAllows(t, rules)
}

func assertUtenaAskPrecedesItsAllows(t *testing.T, rules []rule) {
	t.Helper()
	ask := slices.IndexFunc(rules, func(r rule) bool { return r.pattern == "utena *" })
	for i, r := range rules {
		if r.action == "allow" && strings.HasPrefix(r.pattern, "utena ") && i < ask {
			t.Errorf("the allow %q precedes the ask utena *", r.pattern)
		}
	}
}

func assertOnlyGuardsAndDeniesFollowTheAllows(t *testing.T, rules []rule) {
	t.Helper()
	lastAllow := -1
	for i, r := range rules {
		if r.action == "allow" {
			lastAllow = i
		}
	}
	for _, r := range rules[lastAllow+1:] {
		if r.action == "ask" && !strings.HasPrefix(r.pattern, "*") && r.pattern != "gh * -w*" {
			t.Errorf("the ask %q follows the allows and is not a guard", r.pattern)
		}
	}
}

func TestOpenCodeProviderIsPersonalOnlyAndHoldsOnlyPlaceholders(t *testing.T) {
	if got := renderOpenCode(t, OpenCodeOptions()); strings.Contains(string(got), "provider") || strings.Contains(string(got), "\"model\"") {
		t.Error("the non-personal options must not write a provider or a model")
	}

	got := string(renderOpenCode(t, PersonalOpenCodeOptions()))
	for _, want := range []string{"{env:HOMELAB_LLM_URL}", "{env:HOMELAB_LLM_API_KEY}", "131072", "homelab/qwen3.5-9b"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Count(got, "http") != 1 {
		t.Error("a URL other than the schema is written")
	}
}
