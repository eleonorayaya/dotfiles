package crush

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eleonorayaya/shizuku/app"
	"github.com/eleonorayaya/shizuku/styles"
	"github.com/eleonorayaya/shizuku/styles/themes"
)

func TestPermissionsConfig_NoWholeToolAndSafeTaskLines(t *testing.T) {
	perms := permissionsConfig()["permissions"].(map[string]any)
	if _, ok := perms["allowed_tools"]; ok {
		t.Error("expected no allowed_tools key")
	}
	got := perms["safe_commands"].([]any)
	want := []string{"task build", "task test", "task lint", "task fmt"}
	if len(got) != len(want) {
		t.Fatalf("expected %v, got %v", want, got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("safe_commands[%d] = %v, want %v", i, got[i], want[i])
		}
	}
}

func TestPermissionsConfig_HookEntry(t *testing.T) {
	hooks := permissionsConfig()["hooks"].(map[string]any)
	entries := hooks["PreToolUse"].([]any)
	if len(entries) != 1 {
		t.Fatalf("expected one PreToolUse entry, got %d", len(entries))
	}
	entry := entries[0].(map[string]any)
	if entry["matcher"] != "^(edit|write|multiedit|bash)$" {
		t.Errorf("unexpected matcher %v", entry["matcher"])
	}
	if !strings.HasSuffix(entry["command"].(string), "/.config/crush/hooks/crush-permissions.sh") {
		t.Errorf("unexpected command %v", entry["command"])
	}
}

func TestGenerate_WritesPermissionsWithAndWithoutTheme(t *testing.T) {
	cases := []struct {
		name      string
		ctx       *app.Context
		wantTheme bool
	}{
		{"no theme", &app.Context{OutDir: t.TempDir()}, false},
		{"theme", &app.Context{OutDir: t.TempDir(), Styles: styles.New(styles.WithTheme(themes.Sylveon))}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result, err := New(Options{}).Generate(tc.ctx)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			raw, err := os.ReadFile(result.FileMap["crush.json"])
			if err != nil {
				t.Fatalf("failed to read crush.json: %v", err)
			}
			var cfg map[string]any
			if err := json.Unmarshal(raw, &cfg); err != nil {
				t.Fatalf("invalid json: %v", err)
			}
			for _, key := range []string{"permissions", "hooks"} {
				if _, ok := cfg[key]; !ok {
					t.Errorf("expected key %q", key)
				}
			}
			if _, ok := cfg["options"]; ok != tc.wantTheme {
				t.Errorf("options present = %v, want %v", ok, tc.wantTheme)
			}
			if strings.Contains(strings.ToLower(string(raw)), "yolo") {
				t.Error("expected no yolo setting")
			}
			if _, err := os.Stat(result.FileMap["hooks/crush-permissions.sh"]); err != nil {
				t.Errorf("expected hook script file: %v", err)
			}
		})
	}
}

type hookCase struct {
	name string
	tool string
	cwd  string
	home string
	path string
	cmd  string
	want string
}

func runHook(t *testing.T, script string, c hookCase, home string) string {
	t.Helper()
	cmd := exec.Command("/bin/sh", script)
	cmd.Env = []string{
		"PATH=/usr/bin:/bin",
		"HOME=" + home,
		"CRUSH_TOOL_NAME=" + c.tool,
		"CRUSH_CWD=" + c.cwd,
		"CRUSH_TOOL_INPUT_FILE_PATH=" + c.path,
		"CRUSH_TOOL_INPUT_COMMAND=" + c.cmd,
	}
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("hook failed: %v", err)
	}
	return string(out)
}

func hookScriptPath(t *testing.T) string {
	t.Helper()
	data, err := contents.ReadFile("contents/hooks/crush-permissions.sh")
	if err != nil {
		t.Fatalf("failed to read embedded hook: %v", err)
	}
	path := filepath.Join(t.TempDir(), "crush-permissions.sh")
	if err := os.WriteFile(path, data, 0o755); err != nil {
		t.Fatalf("failed to write hook: %v", err)
	}
	return path
}

func hookRoot(t *testing.T) (root, outside string) {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	outside, err = filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "utena"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "utena", "a.go"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "utena", "link")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "utena", ".git"), []byte("gitdir: x"), 0o644); err != nil {
		t.Fatal(err)
	}
	return root, outside
}

const allowJSON = "{\"decision\":\"allow\"}\n"

func TestHook_Edit(t *testing.T) {
	script := hookScriptPath(t)
	root, outside := hookRoot(t)
	home := t.TempDir()

	allow := []hookCase{
		{name: "absolute", tool: "edit", path: filepath.Join(root, "utena/a.go")},
		{name: "relative", tool: "edit", path: "utena/a.go"},
		{name: "new file", tool: "edit", path: "utena/new.go"},
		{name: "write", tool: "write", path: "utena/a.go"},
		{name: "multiedit", tool: "multiedit", path: "utena/a.go"},
	}
	for _, c := range allow {
		t.Run("allow "+c.name, func(t *testing.T) {
			c.cwd = root
			if got := runHook(t, script, c, home); got != allowJSON {
				t.Errorf("got %q, want allow", got)
			}
		})
	}

	silent := []hookCase{
		{name: "outside", tool: "edit", path: filepath.Join(outside, "x")},
		{name: "dotdot", tool: "edit", path: "../x"},
		{name: "through symlink", tool: "edit", path: "utena/link/x"},
		{name: "symlink itself", tool: "edit", path: "utena/link"},
		{name: "missing dir", tool: "edit", path: "nodir/x"},
		{name: "git config", tool: "edit", path: ".git/config"},
		{name: "git file", tool: "edit", path: "utena/.git"},
		{name: "github", tool: "edit", path: ".github/workflows/x.yml"},
		{name: "husky", tool: "edit", path: ".husky/pre-commit"},
		{name: "envrc", tool: "edit", path: ".envrc"},
		{name: "env", tool: "edit", path: "utena/.env"},
		{name: "crush.json", tool: "edit", path: "crush.json"},
		{name: "crushrc", tool: "edit", path: ".crushrc"},
		{name: "Taskfile", tool: "edit", path: "Taskfile.yml"},
		{name: "scripts", tool: "edit", path: "scripts/x.sh"},
		{name: "pem", tool: "edit", path: "key.pem"},
		{name: "empty path", tool: "edit", path: ""},
		{name: "view tool", tool: "view", path: "utena/a.go"},
		{name: "lower taskfile", tool: "edit", path: "utena/taskfile.yml"},
		{name: "upper TASKFILE", tool: "edit", path: "utena/TASKFILE.yml"},
		{name: "makefile", tool: "edit", path: "utena/makefile"},
		{name: "upper .CRUSH.json", tool: "edit", path: "utena/.CRUSH.json"},
		{name: "mixed .Crushrc", tool: "edit", path: "utena/.Crushrc"},
	}
	for _, c := range silent {
		t.Run("silent "+c.name, func(t *testing.T) {
			c.cwd = root
			if got := runHook(t, script, c, home); got != "" {
				t.Errorf("got %q, want silence", got)
			}
		})
	}

	t.Run("silent when cwd is root", func(t *testing.T) {
		c := hookCase{tool: "edit", cwd: "/", path: filepath.Join(root, "utena/a.go")}
		if got := runHook(t, script, c, home); got != "" {
			t.Errorf("got %q, want silence", got)
		}
	})

	t.Run("silent when cwd is HOME", func(t *testing.T) {
		homeReal, err := filepath.EvalSymlinks(home)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(homeReal, "a.go"), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		c := hookCase{tool: "edit", cwd: homeReal, path: "a.go"}
		if got := runHook(t, script, c, home); got != "" {
			t.Errorf("got %q, want silence", got)
		}
	})
}

func TestHook_Bash(t *testing.T) {
	script := hookScriptPath(t)
	root, outside := hookRoot(t)
	home := t.TempDir()
	rewrite := func(cmd, dir string) string {
		return "{\"updated_input\":{\"command\":\"" + cmd + "\",\"working_dir\":\"" + dir + "\"}}\n"
	}

	cases := []hookCase{
		{name: "cd task build", cmd: "cd utena && task build", want: rewrite("task build", root+"/utena")},
		{name: "absolute dir git status", cmd: "cd " + root + "/utena && git status", want: rewrite("git status", root+"/utena")},
		{name: "gh pr view", cmd: "gh pr view 12 --json state", want: allowJSON},
		{name: "cd gh pr list", cmd: "cd utena && gh pr list", want: "{\"decision\":\"allow\",\"updated_input\":{\"command\":\"gh pr list\",\"working_dir\":\"" + root + "/utena\"}}\n"},
		{name: "cd git push", cmd: "cd utena && git push", want: rewrite("git push", root+"/utena")},
		{name: "cd dotdot", cmd: "cd ../outside && task build"},
		{name: "cd outside", cmd: "cd " + outside + " && task build"},
		{name: "plain task build", cmd: "task build"},
		{name: "git push", cmd: "git push"},
		{name: "chain with rm", cmd: "cd utena && task build; rm x"},
		{name: "newline", cmd: "task build\nrm x"},
		{name: "gh and rm", cmd: "gh pr view 12 && rm x"},
		{name: "gh pr create", cmd: "gh pr create"},
		{name: "gh api", cmd: "gh api x"},
		{name: "gh substitution", cmd: "gh pr view $(x)"},
		{name: "echo quoted", cmd: "echo \"x\""},
		{name: "empty", cmd: ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			c.tool = "bash"
			c.cwd = root
			if got := runHook(t, script, c, home); got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}
