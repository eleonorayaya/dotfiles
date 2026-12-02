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

var personal = Options{Provider: "homelab", BaseURLEnv: "HOMELAB_LLM_URL", APIKeyEnv: "HOMELAB_LLM_API_KEY", Model: "qwen3.5-9b", Context: 131072}

func render(t *testing.T, opts Options) []byte {
	t.Helper()
	ctx := &app.Context{OutDir: t.TempDir(), Styles: styles.New(styles.WithTheme(themes.Sylveon))}
	result, err := New(opts).Generate(ctx)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.DestDir != "~/.config/opencode/" {
		t.Errorf("unexpected dest dir %q", result.DestDir)
	}
	data, err := os.ReadFile(result.FileMap[configFile])
	if err != nil {
		t.Fatalf("failed to read the config: %v", err)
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

func TestPermissionBashEndsWithTheSevenAsksAndNoAllowFollowsThem(t *testing.T) {
	bash := child(t, permission(t), "bash")
	keys := keysOf(bash)
	asks := []string{"*>*", "*--output*", "*--no-index*", "*--ext-diff*", "*--textconv*", "*--web*", "* -w*"}
	if keys[0] != "*" || value(bash, "*") != "ask" {
		t.Errorf("first key %q", keys[0])
	}
	if !slices.Equal(keys[len(keys)-len(asks):], asks) {
		t.Errorf("last keys %v", keys[len(keys)-len(asks):])
	}
	for _, e := range bash[:len(bash)-len(asks)] {
		if strings.Contains(e.key, ">") || strings.Contains(e.key, "--output") || strings.Contains(e.key, "--no-index") {
			t.Errorf("an allow before the asks mentions an ask pattern: %q", e.key)
		}
	}
	for _, e := range bash[1 : len(bash)-len(asks)] {
		if value(bash, e.key) != "allow" {
			t.Errorf("%q is not allow", e.key)
		}
		if strings.HasSuffix(e.key, "*") && (strings.HasPrefix(e.key, "task") || strings.HasPrefix(e.key, "git diff")) {
			t.Errorf("%q ends in an argument wildcard", e.key)
		}
		for _, word := range []string{"cat", "ls", "head"} {
			if e.key == word || strings.HasPrefix(e.key, word+" ") {
				t.Errorf("%q must not be allowed", e.key)
			}
		}
	}
	for _, want := range []string{"task build", "task test", "task lint", "task fmt", "git diff", "git diff --stat", "git diff --cached", "git diff --cached --stat", "git diff --name-only", "git status *", "git log *", "git show *", "gh pr view *", "gh issue list *", "gh repo view *"} {
		if value(bash, want) != "allow" {
			t.Errorf("%q is not allowed", want)
		}
	}
}
