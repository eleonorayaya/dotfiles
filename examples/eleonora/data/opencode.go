package data

import "github.com/eleonorayaya/shizuku/agents/opencode"

func PersonalOpenCodeOptions() opencode.Options {
	opts := OpenCodeOptions()
	opts.Provider = "homelab"
	opts.BaseURL = "{env:HOMELAB_LLM_URL}"
	opts.APIKey = "{env:HOMELAB_LLM_API_KEY}"
	opts.Large = "qwen3.5-9b"
	opts.Small = "qwen3.5-9b"
	opts.Context = 131072
	return opts
}

func OpenCodeOptions() opencode.Options {
	return opencode.Options{
		AllowedBashCommands: []string{
			"task build",
			"task test",
			"task lint",
			"task fmt",
			"git diff",
			"git diff --stat",
			"git diff --cached",
			"git diff --cached --stat",
			"git diff --name-only",
			"git show:*",
			"gh pr diff:*",
			"gh pr status:*",
			"gh issue view:*",
			"gh issue list:*",
			"gh repo view:*",
		},
		DeniedBashCommands: ClaudeOptions().DeniedBashCommands,
		Exclude: []string{
			"task:*",
			"go build:*",
			"go vet:*",
			"go mod tidy:*",
			"swift build:*",
			"npm install",
			"git stash:*",
			"git grep:*",
			"git ls-remote:*",
			"git diff:*",
			"gh run watch:*",
		},
	}
}
