package crush

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eleonorayaya/shizuku/app"
)

const (
	allowJSON = "{\"decision\":\"allow\"}\n"
	denyJSON  = "{\"decision\":\"deny\",\"reason\":\"denied by shared policy\"}\n"
)

type hookEnv struct {
	script  string
	root    string
	home    string
	outside string
}

func newHookEnv(t *testing.T, opts Options, agents app.AgentContext) hookEnv {
	t.Helper()
	captureWarnings(t)
	result, err := New(opts).Generate(&app.Context{OutDir: t.TempDir()}, agents)
	if err != nil {
		t.Fatal(err)
	}
	script := result.FileMap["hooks/crush-permissions.sh"]
	raw, err := os.ReadFile(script)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(raw), "#!/bin/sh\n") {
		t.Fatalf("the script must start with its shebang, got %q", raw[:20])
	}

	resolve := func(dir string) string {
		real, err := filepath.EvalSymlinks(dir)
		if err != nil {
			t.Fatal(err)
		}
		return real
	}
	env := hookEnv{
		script:  script,
		root:    resolve(t.TempDir()),
		home:    resolve(t.TempDir()),
		outside: resolve(t.TempDir()),
	}
	if err := os.MkdirAll(filepath.Join(env.root, "utena"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(env.root, "utena", "a.go"), []byte("package a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(env.outside, filepath.Join(env.root, "utena", "link")); err != nil {
		t.Fatal(err)
	}
	return env
}

func (e hookEnv) run(t *testing.T, cwd string, vars ...string) string {
	t.Helper()
	cmd := exec.Command("/bin/sh", e.script)
	cmd.Env = append([]string{"PATH=/usr/bin:/bin", "HOME=" + e.home, "CRUSH_CWD=" + cwd}, vars...)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("hook failed: %v", err)
	}
	return string(out)
}

func (e hookEnv) bash(t *testing.T, command string) string {
	return e.run(t, e.root, "CRUSH_TOOL_NAME=bash", "CRUSH_TOOL_INPUT_COMMAND="+command)
}

func (e hookEnv) edit(t *testing.T, tool, path string) string {
	return e.run(t, e.root, "CRUSH_TOOL_NAME="+tool, "CRUSH_TOOL_INPUT_FILE_PATH="+path)
}

func rewrite(command, dir string) string {
	return "{\"updated_input\":{\"command\":\"" + command + "\",\"working_dir\":\"" + dir + "\"}}\n"
}

func rewriteAllow(command, dir string) string {
	return "{\"decision\":\"allow\",\"updated_input\":{\"command\":\"" + command + "\",\"working_dir\":\"" + dir + "\"}}\n"
}

func hookOptions() (Options, app.AgentContext) {
	opts := sampleOptions()
	agents := sampleAgents()
	agents.AgentConfigs[0].AllowedBashCommands = append(agents.AgentConfigs[0].AllowedBashCommands, "acli jira workitem view:*")
	return opts, agents
}

func TestHookEdit(t *testing.T) {
	opts, agents := hookOptions()
	e := newHookEnv(t, opts, agents)

	for name, c := range map[string]struct{ tool, path string }{
		"absolute":  {"edit", filepath.Join(e.root, "utena", "a.go")},
		"relative":  {"edit", "utena/a.go"},
		"new file":  {"edit", "utena/new.go"},
		"write":     {"write", "utena/a.go"},
		"multiedit": {"multiedit", "utena/a.go"},
	} {
		if got := e.edit(t, c.tool, c.path); got != allowJSON {
			t.Errorf("%s: expected allow, got %q", name, got)
		}
	}

	for name, c := range map[string]struct{ tool, path string }{
		"outside":           {"edit", filepath.Join(e.outside, "x")},
		"parent":            {"edit", "../x"},
		"through symlink":   {"edit", "utena/link/x"},
		"symlink itself":    {"edit", "utena/link"},
		"missing directory": {"edit", "nope/x.go"},
		"git config":        {"edit", ".git/config"},
		"github":            {"edit", ".github/workflows/x.yml"},
		"husky":             {"edit", ".husky/pre-commit"},
		"envrc":             {"edit", ".envrc"},
		"env":               {"edit", "utena/.env"},
		"crush json":        {"edit", "crush.json"},
		"crushrc":           {"edit", ".crushrc"},
		"taskfile":          {"edit", "Taskfile.yml"},
		"scripts":           {"edit", "scripts/x.sh"},
		"pem":               {"edit", "key.pem"},
		"empty":             {"edit", ""},
		"view tool":         {"view", "utena/a.go"},
		"lower taskfile":    {"edit", "utena/taskfile.yml"},
		"upper taskfile":    {"edit", "utena/TASKFILE.yml"},
		"makefile":          {"edit", "utena/makefile"},
		"upper crush json":  {"edit", "utena/.CRUSH.json"},
		"mixed crushrc":     {"edit", "utena/.Crushrc"},
		"pre-commit":        {"edit", ".pre-commit-config.yaml"},
		"lefthook":          {"edit", "lefthook.yml"},
		"dot lefthook":      {"edit", "utena/.lefthook.yml"},
		"mcp json":          {"edit", ".mcp.json"},
		"mise":              {"edit", "mise.toml"},
		"dot mise":          {"edit", "utena/.Mise.toml"},
		"vscode":            {"edit", ".vscode/tasks.json"},
		"justfile":          {"edit", "utena/Justfile"},
	} {
		if got := e.edit(t, c.tool, c.path); got != "" {
			t.Errorf("%s: expected silence, got %q", name, got)
		}
	}

	if err := os.WriteFile(filepath.Join(e.root, "utena", ".git"), []byte("gitdir: x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := e.edit(t, "edit", "utena/.git"); got != "" {
		t.Errorf(".git as a file: expected silence, got %q", got)
	}

	if got := e.run(t, "/", "CRUSH_TOOL_NAME=edit", "CRUSH_TOOL_INPUT_FILE_PATH=/utena/a.go"); got != "" {
		t.Errorf("root cwd: expected silence, got %q", got)
	}
	if err := os.WriteFile(filepath.Join(e.home, "a.go"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := e.run(t, e.home, "CRUSH_TOOL_NAME=edit", "CRUSH_TOOL_INPUT_FILE_PATH=a.go"); got != "" {
		t.Errorf("home cwd: expected silence, got %q", got)
	}
}

func TestHookBashRewriteAndAllow(t *testing.T) {
	opts, agents := hookOptions()
	e := newHookEnv(t, opts, agents)
	utena := filepath.Join(e.root, "utena")

	for command, want := range map[string]string{
		"cd utena && task build":               rewrite("task build", utena),
		"cd " + utena + " && git status":       rewrite("git status", utena),
		"cd utena && gh pr list":               rewriteAllow("gh pr list", utena),
		"cd utena && git push":                 rewrite("git push", utena),
		"cd utena && go build ./...":           rewriteAllow("go build ./...", utena),
		"gh pr view 12 --json state":           allowJSON,
		"git --version":                        allowJSON,
		"go build ./...":                       allowJSON,
		"go vet ./...":                         allowJSON,
		"go mod tidy":                          allowJSON,
		"brew --prefix openssl":                allowJSON,
		"acli jira workitem view ABC-1 --json": allowJSON,
	} {
		if got := e.bash(t, command); got != want {
			t.Errorf("%q:\n got %q\nwant %q", command, got, want)
		}
	}
}

func TestHookBashStaysSilent(t *testing.T) {
	opts, agents := hookOptions()
	e := newHookEnv(t, opts, agents)

	for _, command := range []string{
		"",
		"task build",
		"task run -- sync",
		"npm install",
		"npx nx build",
		"git push",
		"git stash drop",
		"git status",
		"git diff",
		"git diff --ext-diff",
		"git ls-remote --upload-pack=./x .",
		"git ls-remote origin",
		"git --version --output=x",
		"git --version -O x",
		"go build -o /usr/local/bin/x",
		"go build -o bin/x ./cmd",
		"go build -o=bin/x ./cmd",
		"go build -o .git/hooks/pre-commit ./...",
		"go build -o Taskfile.yml ./...",
		"go build --output=/etc/x",
		"go build ../x",
		"go build ./.. ",
		"go build -toolexec ./x ./...",
		"go build -toolexec=./x ./...",
		"go vet -vettool=./x",
		"go build -exec ./x",
		"brew --prefix ~/x",
		"gh pr create",
		"gh api x",
		"gh pr view $(x)",
		"gh pr view 1; rm x",
		"gh pr view 1 && rm x",
		"gh pr view 1\nrm x",
		"gh pr view https://github.com/o/r/pull/1",
		"gh pr view 1 > out",
		"acli jira workitem view \"ABC-1\"",
		"echo \"x\"",
		"bash -c 'aws x'",
		"cd ../outside && task build",
		"cd " + e.outside + " && task build",
		"cd utena/link && task build",
		"cd utena && task build; rm x",
		"task build\nrm x",
		"sudo ls",
		"xargs ls",
		"curl http://x",
	} {
		if got := e.bash(t, command); got != "" {
			t.Errorf("%q: expected silence, got %q", command, got)
		}
	}
}

func TestHookDeniesAwsInEverySegment(t *testing.T) {
	opts, agents := hookOptions()
	e := newHookEnv(t, opts, agents)

	for _, command := range []string{
		"aws",
		"aws s3 ls",
		"aws\ts3 ls",
		"cd d && aws s3 ls",
		"true; aws x",
		"x | aws y",
		"x || aws y",
		"(aws x)",
		"{ aws x; }",
		"echo $(aws x)",
		"echo `aws x`",
		"echo hi\naws x",
		"command aws x",
		"time aws x",
		"exec aws x",
		"builtin aws x",
		"/usr/local/bin/aws x",
		"./aws x",
		"AWS_PROFILE=prod aws s3 ls",
		"AWS_PROFILE=prod AWS_REGION=eu-west-1 aws s3 ls",
		"FOO=1 command aws x",
		"  aws x",
		"cd utena && aws s3 ls",
	} {
		if got := e.bash(t, command); got != denyJSON {
			t.Errorf("%q: expected deny, got %q", command, got)
		}
	}

	for _, command := range []string{"echo aws", "awsome x", "cat aws.txt", "AWS_PROFILE=prod echo hi", "grep aws file"} {
		if got := e.bash(t, command); got == denyJSON {
			t.Errorf("%q: must not be denied", command)
		}
	}

	if got := e.run(t, "/", "CRUSH_TOOL_NAME=bash", "CRUSH_TOOL_INPUT_COMMAND=aws s3 ls"); got != denyJSON {
		t.Errorf("deny must not depend on the working directory, got %q", got)
	}
	if got := e.run(t, e.home, "CRUSH_TOOL_NAME=bash", "CRUSH_TOOL_INPUT_COMMAND=aws s3 ls"); got != denyJSON {
		t.Errorf("deny must not depend on the working directory, got %q", got)
	}
}

func TestHookIgnoresOtherTools(t *testing.T) {
	opts, agents := hookOptions()
	e := newHookEnv(t, opts, agents)
	if got := e.run(t, e.root, "CRUSH_TOOL_NAME=view", "CRUSH_TOOL_INPUT_COMMAND=aws x"); got != "" {
		t.Errorf("expected silence, got %q", got)
	}
}

func TestHookWithoutDenyEntriesOrPrefixes(t *testing.T) {
	e := newHookEnv(t, Options{}, app.AgentContext{})
	if got := e.bash(t, "aws s3 ls"); got != "" {
		t.Errorf("expected silence without deny entries, got %q", got)
	}
	if got := e.bash(t, "gh pr view 1"); got != "" {
		t.Errorf("expected silence without allow prefixes, got %q", got)
	}
	if got := e.bash(t, "cd utena && task build"); got != rewrite("task build", filepath.Join(e.root, "utena")) {
		t.Errorf("the cd rewrite does not depend on the policy, got %q", got)
	}
}

func TestSyncedHookIsExecutable(t *testing.T) {
	opts, agents := hookOptions()
	captureWarnings(t)
	result, err := New(opts).Generate(&app.Context{OutDir: t.TempDir()}, agents)
	if err != nil {
		t.Fatal(err)
	}
	dest := t.TempDir()
	if err := app.SyncAppFiles(result.FileMap, dest); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(dest, "hooks", "crush-permissions.sh"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0o111 == 0 {
		t.Errorf("synced hook must be executable, mode %v", info.Mode())
	}
}
