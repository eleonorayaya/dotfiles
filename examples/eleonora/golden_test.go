package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const (
	updateGoldenEnv = "SHIZUKU_UPDATE_GOLDEN"
	homePlaceholder = "<HOME>"
)

var goldenProfiles = []string{"desktop", "work", "personal", "coder"}

func readTree(t *testing.T, root string) map[string]string {
	t.Helper()
	tree := map[string]string{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		content, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		tree[filepath.ToSlash(rel)] = string(content)
		return nil
	})
	if err != nil {
		t.Fatalf("failed to read %s: %v", root, err)
	}
	return tree
}

func readFileMap(t *testing.T, fileMap map[string]string) map[string]string {
	t.Helper()
	out := map[string]string{}
	for name, p := range fileMap {
		content, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("failed to read generated %s: %v", name, err)
		}
		out[name] = string(content)
	}
	return out
}

func claudeOutput(t *testing.T, profile string) map[string]string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)

	generate := func() map[string]string {
		agents, ctx, agentCtx, err := newBuilder().ProfileAgents(profile, t.TempDir())
		if err != nil {
			t.Fatalf("ProfileAgents: %v", err)
		}
		for _, a := range agents {
			if a.Name() != "claude" {
				continue
			}
			result, err := a.Generate(ctx, agentCtx)
			if err != nil {
				t.Fatalf("Generate: %v", err)
			}
			return readFileMap(t, result.FileMap)
		}
		t.Fatalf("profile %s has no claude agent", profile)
		return nil
	}

	first := generate()
	second := generate()
	if len(first) != len(second) {
		t.Fatalf("generate is not deterministic: %d files then %d", len(first), len(second))
	}
	for name, content := range first {
		if second[name] != content {
			t.Fatalf("generate is not deterministic: %s differs between runs", name)
		}
	}

	agents, ctx, agentCtx, err := newBuilder().ProfileAgents(profile, t.TempDir())
	if err != nil {
		t.Fatalf("ProfileAgents: %v", err)
	}
	for _, a := range agents {
		if a.Name() == "claude" {
			if err := a.Sync(ctx, agentCtx); err != nil {
				t.Fatalf("Sync: %v", err)
			}
		}
	}

	out := map[string]string{}
	for name, content := range first {
		out["generate/"+name] = strings.ReplaceAll(content, home, homePlaceholder)
	}
	for name, content := range readTree(t, home) {
		out["home/"+name] = strings.ReplaceAll(content, home, homePlaceholder)
	}
	return out
}

func TestClaudeGolden(t *testing.T) {
	for _, profile := range goldenProfiles {
		t.Run(profile, func(t *testing.T) {
			got := claudeOutput(t, profile)
			dir := filepath.Join("testdata", "claude-"+profile)

			if os.Getenv(updateGoldenEnv) != "" {
				if err := os.RemoveAll(dir); err != nil {
					t.Fatal(err)
				}
				for name, content := range got {
					dest := filepath.Join(dir, filepath.FromSlash(name))
					if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(dest, []byte(content), 0o644); err != nil {
						t.Fatal(err)
					}
				}
				return
			}

			want := readTree(t, dir)
			names := make([]string, 0, len(got))
			for name := range got {
				names = append(names, name)
			}
			for name := range want {
				if _, ok := got[name]; !ok {
					names = append(names, name)
				}
			}
			slices.Sort(names)
			for _, name := range slices.Compact(names) {
				g, gotOK := got[name]
				w, wantOK := want[name]
				switch {
				case !gotOK:
					t.Errorf("%s: in golden, not generated", name)
				case !wantOK:
					t.Errorf("%s: generated, not in golden", name)
				case g != w:
					t.Errorf("%s differs from golden:\n%s", name, firstDiff(w, g))
				}
			}
		})
	}
}

func firstDiff(want, got string) string {
	wl := strings.Split(want, "\n")
	gl := strings.Split(got, "\n")
	for i := 0; i < max(len(wl), len(gl)); i++ {
		var w, g string
		if i < len(wl) {
			w = wl[i]
		}
		if i < len(gl) {
			g = gl[i]
		}
		if w != g {
			return fmt.Sprintf("line %d\n  want: %s\n  got:  %s", i+1, w, g)
		}
	}
	return "(no line difference)"
}
