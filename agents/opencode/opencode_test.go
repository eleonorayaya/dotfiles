package opencode

import (
	"bytes"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/eleonorayaya/shizuku/app"
	"github.com/eleonorayaya/shizuku/styles"
	"github.com/eleonorayaya/shizuku/styles/themes"
)

const configFile = "opencode.jsonc"

var personal = Options{Provider: "homelab", BaseURL: "{env:HOMELAB_LLM_URL}", APIKey: "{env:HOMELAB_LLM_API_KEY}", Large: "qwen3.5-9b", Small: "qwen3.5-9b", Context: 131072}

var guardAsks = []string{"*>*", "*--output*", "*--no-index*", "*--ext-diff*", "*--textconv*", "*--web*", "*--watch*", "* -w*"}

func generate(t *testing.T, opts Options, configs ...app.AgentConfig) ([]byte, error) {
	t.Helper()
	ctx := &app.Context{OutDir: t.TempDir(), Styles: styles.New(styles.WithTheme(themes.Sylveon))}
	result, err := New(opts).Generate(ctx, app.AgentContext{AgentConfigs: configs})
	if err != nil {
		return nil, err
	}
	if result.DestDir != "~/.config/opencode/" {
		t.Errorf("unexpected dest dir %q", result.DestDir)
	}
	data, err := os.ReadFile(result.FileMap[configFile])
	if err != nil {
		t.Fatalf("failed to read the config: %v", err)
	}
	return data, nil
}

func render(t *testing.T, opts Options, configs ...app.AgentConfig) []byte {
	t.Helper()
	data, err := generate(t, opts, configs...)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	return data
}

type entry struct {
	key string
	raw json.RawMessage
}

func entries(t *testing.T, raw []byte) []entry {
	t.Helper()
	dec := json.NewDecoder(bytes.NewReader(raw))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		t.Fatalf("not an object: %v %v", tok, err)
	}
	var out []entry
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			t.Fatal(err)
		}
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			t.Fatal(err)
		}
		out = append(out, entry{key: tok.(string), raw: value})
	}
	return out
}

func keysOf(es []entry) []string {
	keys := make([]string, len(es))
	for i, e := range es {
		keys[i] = e.key
	}
	return keys
}

func child(t *testing.T, es []entry, key string) []entry {
	t.Helper()
	for _, e := range es {
		if e.key == key {
			return entries(t, e.raw)
		}
	}
	t.Fatalf("no key %q in %v", key, keysOf(es))
	return nil
}

func value(es []entry, key string) string {
	for _, e := range es {
		if e.key == key {
			return strings.Trim(string(e.raw), "\"")
		}
	}
	return ""
}

func bashRules(t *testing.T, opts Options, configs ...app.AgentConfig) []entry {
	t.Helper()
	return child(t, child(t, entries(t, render(t, opts, configs...)), "permission"), "bash")
}

func keysWith(es []entry, action string) []string {
	var keys []string
	for _, e := range es {
		if strings.Trim(string(e.raw), "\"") == action {
			keys = append(keys, e.key)
		}
	}
	return keys
}

func TestGenerateIsValidCommentFreeJSONWithTheSchema(t *testing.T) {
	for _, opts := range []Options{{}, personal} {
		data := render(t, opts)
		if !json.Valid(data) {
			t.Fatalf("not valid JSON:\n%s", data)
		}
		for _, line := range strings.Split(string(data), "\n") {
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "//") || strings.HasPrefix(trimmed, "/*") {
				t.Errorf("comment line %q", line)
			}
		}
		top := entries(t, data)
		if value(top, "$schema") != "https://opencode.ai/config.json" {
			t.Error("the schema is missing")
		}
		if value(top, "autoupdate") != "false" {
			t.Error("autoupdate must be false")
		}
		if strings.Contains(string(data), "<no value>") {
			t.Error("a template value is unset")
		}
	}
}

func TestGenerateWithoutAProviderHasNoProviderOrModel(t *testing.T) {
	top := entries(t, render(t, Options{}))
	for _, key := range []string{"provider", "model", "small_model"} {
		if slices.Contains(keysOf(top), key) {
			t.Errorf("unexpected key %q", key)
		}
	}
}

func TestGenerateWithAProviderWritesOnlyEnvPlaceholders(t *testing.T) {
	data := render(t, personal)
	top := entries(t, data)
	if value(top, "model") != "homelab/qwen3.5-9b" || value(top, "small_model") != "homelab/qwen3.5-9b" {
		t.Errorf("models %q %q", value(top, "model"), value(top, "small_model"))
	}
	provider := child(t, child(t, top, "provider"), "homelab")
	if value(provider, "npm") != "@ai-sdk/openai-compatible" {
		t.Errorf("npm %q", value(provider, "npm"))
	}
	options := child(t, provider, "options")
	if value(options, "baseURL") != "{env:HOMELAB_LLM_URL}" || value(options, "apiKey") != "{env:HOMELAB_LLM_API_KEY}" {
		t.Errorf("options %q %q", value(options, "baseURL"), value(options, "apiKey"))
	}
	limit := child(t, child(t, child(t, provider, "models"), "qwen3.5-9b"), "limit")
	if value(limit, "context") != "131072" || value(limit, "output") != "16384" {
		t.Errorf("limit %q %q", value(limit, "context"), value(limit, "output"))
	}
	if strings.Count(string(data), "http") != 1 {
		t.Error("a URL other than the schema is written")
	}
}

func TestGenerateRefusesAProviderValueThatIsNotAnEnvPlaceholder(t *testing.T) {
	for _, opts := range []Options{
		{Provider: "p", BaseURL: "https://example.test", APIKey: "{env:KEY}", Large: "m"},
		{Provider: "p", BaseURL: "{env:URL}", APIKey: "sk-secret-value", Large: "m"},
	} {
		_, err := generate(t, opts)
		if err == nil {
			t.Fatal("expected an error")
		}
		if strings.Contains(err.Error(), "sk-secret-value") || strings.Contains(err.Error(), "example.test") {
			t.Errorf("the error leaks a value: %v", err)
		}
	}
}

func TestGenerateWritesASecondModelWhenSmallDiffers(t *testing.T) {
	opts := personal
	opts.Small = "tiny"
	top := entries(t, render(t, opts))
	models := child(t, child(t, child(t, top, "provider"), "homelab"), "models")
	if !slices.Equal(keysOf(models), []string{"qwen3.5-9b", "tiny"}) || value(top, "small_model") != "homelab/tiny" {
		t.Errorf("models %v small %q", keysOf(models), value(top, "small_model"))
	}
}

func TestGenerateUsesTheLargeModelWhenSmallIsEmpty(t *testing.T) {
	opts := personal
	opts.Small = ""
	top := entries(t, render(t, opts))
	models := child(t, child(t, child(t, top, "provider"), "homelab"), "models")
	if !slices.Equal(keysOf(models), []string{"qwen3.5-9b"}) || value(top, "small_model") != "homelab/qwen3.5-9b" {
		t.Errorf("models %v small %q", keysOf(models), value(top, "small_model"))
	}
}

func permission(t *testing.T) []entry {
	t.Helper()
	return child(t, entries(t, render(t, personal)), "permission")
}

func TestPermissionStartsWithTheCatchAllAsk(t *testing.T) {
	perm := permission(t)
	if perm[0].key != "*" || value(perm, "*") != "ask" {
		t.Errorf("first key %q", perm[0].key)
	}
	if slices.Contains(keysOf(perm), "external_directory") {
		t.Error("external_directory must not be written")
	}
}

func TestPermissionReadKeepsTheExampleAllowAfterTheEnvAsks(t *testing.T) {
	read := child(t, permission(t), "read")
	keys := keysOf(read)
	if keys[0] != "*" || value(read, "*") != "allow" {
		t.Errorf("keys %v", keys)
	}
	if slices.Index(keys, "*.env.example") < slices.Index(keys, "*.env.*") || value(read, "*.env.example") != "allow" {
		t.Errorf("*.env.example must follow *.env.* and allow: %v", keys)
	}
	for _, key := range []string{"*.env", "*.env.*", "*secret*", "*credential*", "*.pem", "*.key", "*id_rsa*", "*.netrc"} {
		if value(read, key) != "ask" {
			t.Errorf("read %q is not ask", key)
		}
	}
}

func TestPermissionEditAllowsThenAsksForSensitivePaths(t *testing.T) {
	edit := child(t, permission(t), "edit")
	if edit[0].key != "*" || value(edit, "*") != "allow" {
		t.Errorf("keys %v", keysOf(edit))
	}
	for _, key := range []string{"*.env", "*.env.*", "*secret*", "*.git/*", "*Taskfile*", "*scripts/*", "*opencode.json*", "*.opencode/*"} {
		if value(edit, key) != "ask" {
			t.Errorf("edit %q is not ask", key)
		}
	}
}

func TestBashRendersAllowsAsksAndDeniesInFixedOrder(t *testing.T) {
	bash := bashRules(t,
		Options{AllowedBashCommands: []string{"task build", "git show:*"}, DeniedBashCommands: []string{"aws", "aws:*"}},
		app.AgentConfig{AllowedBashCommands: []string{"git status:*"}, SandboxExcludedCommands: []string{"git push *", "pup auth refresh"}},
	)

	want := []string{"*", "task build", "git show *", "git status *", "git push *", "pup auth refresh"}
	want = append(want, guardAsks...)
	want = append(want, "aws", "aws *")
	if !slices.Equal(keysOf(bash), want) {
		t.Errorf("keys %v, want %v", keysOf(bash), want)
	}
	if !slices.Equal(keysWith(bash, "deny"), []string{"aws", "aws *"}) {
		t.Errorf("denies %v", keysWith(bash, "deny"))
	}
}

func TestBashExcludeDropsASharedAllowButNotAnOwnOne(t *testing.T) {
	bash := bashRules(t,
		Options{AllowedBashCommands: []string{"task build"}, Exclude: []string{"task:*", "go build:*"}},
		app.AgentConfig{AllowedBashCommands: []string{"task:*", "go build:*", "go test:*"}},
	)

	if got := keysWith(bash, "allow"); !slices.Equal(got, []string{"task build", "go test *"}) {
		t.Errorf("allows %v", got)
	}
}

func TestBashAnAskAfterAnAllowWinsAndAnExactAllowStaysExact(t *testing.T) {
	bash := bashRules(t, Options{DeniedBashCommands: []string{"git push:*"}},
		app.AgentConfig{AllowedBashCommands: []string{"git ls-remote:*", "git push:*", "git diff"}, SandboxExcludedCommands: []string{"git ls-remote *", "git push *"}},
	)

	if got := keysWith(bash, "allow"); !slices.Equal(got, []string{"git diff"}) {
		t.Errorf("allows %v", got)
	}
	if got := keysWith(bash, "ask"); slices.Contains(got, "git push *") || !slices.Contains(got, "git ls-remote *") {
		t.Errorf("asks %v", got)
	}
	if got := keysWith(bash, "deny"); !slices.Equal(got, []string{"git push *"}) {
		t.Errorf("denies %v", got)
	}
	seen := map[string]bool{}
	for _, k := range keysOf(bash) {
		if seen[k] {
			t.Errorf("duplicate key %q", k)
		}
		seen[k] = true
	}
}

func TestBashAnInvalidAllowIsSkippedAndAnInvalidAskOrDenyFails(t *testing.T) {
	bash := bashRules(t, Options{}, app.AgentConfig{AllowedBashCommands: []string{"echo $HOME:*", "ls:*"}})
	if got := keysWith(bash, "allow"); !slices.Equal(got, []string{"ls *"}) {
		t.Errorf("allows %v", got)
	}

	if _, err := generate(t, Options{}, app.AgentConfig{SandboxExcludedCommands: []string{"rm -rf *; x"}}); err == nil {
		t.Error("expected an error for an invalid ask")
	}
	if _, err := generate(t, Options{DeniedBashCommands: []string{"aws*"}}); err == nil {
		t.Error("expected an error for an invalid deny")
	}
}

func TestBashSectionOrderDoesNotDependOnTheCollectionOrder(t *testing.T) {
	a := app.AgentConfig{AllowedBashCommands: []string{"a:*"}, SandboxExcludedCommands: []string{"x *"}}
	b := app.AgentConfig{AllowedBashCommands: []string{"b:*"}, SandboxExcludedCommands: []string{"y *"}}
	for _, configs := range [][]app.AgentConfig{{a, b}, {b, a}} {
		keys := keysOf(bashRules(t, Options{DeniedBashCommands: []string{"d"}}, configs...))
		last := slices.Index(keys, "d")
		firstAsk := slices.IndexFunc(keys, func(k string) bool { return k == "x *" || k == "y *" })
		lastAllow := slices.IndexFunc(keys, func(k string) bool { return k == "a *" || k == "b *" })
		if last != len(keys)-1 || firstAsk < lastAllow {
			t.Errorf("keys %v", keys)
		}
	}
}

func TestBashGuardAsksAreFollowedOnlyByDeniesAndNoAllowFollowsAnAsk(t *testing.T) {
	bash := bashRules(t, Options{DeniedBashCommands: []string{"aws:*"}},
		app.AgentConfig{AllowedBashCommands: []string{"git status:*"}, SandboxExcludedCommands: []string{"git push *"}},
	)

	seenAsk := false
	for _, e := range bash[1:] {
		action := value(bash, e.key)
		if action == "allow" && seenAsk {
			t.Errorf("allow %q after an ask or deny", e.key)
		}
		if action != "allow" {
			seenAsk = true
		}
	}
	start := slices.Index(keysOf(bash), guardAsks[0])
	tail := bash[start+len(guardAsks):]
	if !slices.Equal(keysOf(bash[start:start+len(guardAsks)]), guardAsks) {
		t.Errorf("guards %v", keysOf(bash[start:]))
	}
	for _, e := range tail {
		if value(tail, e.key) != "deny" {
			t.Errorf("%q after the guards is not a deny", e.key)
		}
	}
}
