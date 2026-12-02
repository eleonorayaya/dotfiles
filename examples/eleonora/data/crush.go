package data

import "github.com/eleonorayaya/shizuku/agents/crush"

func CrushOptions() crush.Options {
	policy := AgentPolicy()
	policy.UserMcpServers = nil
	return crush.Options{
		Policy: policy,
		Exclude: []string{
			"task:*",
			"npx nx:*",
			"npm install",
			"git stash:*",
			"git ls-remote:*",
		},
		ExtraAllowed: []string{
			"task build",
			"task test",
			"task lint",
			"task fmt",
		},
	}
}

func PersonalCrushOptions() crush.Options {
	opts := CrushOptions()
	opts.Policy.UserMcpServers = AgentPolicy().UserMcpServers
	opts.Provider = "homelab"
	opts.BaseURL = "$HOMELAB_LLM_URL"
	opts.APIKey = "$HOMELAB_LLM_API_KEY"
	opts.Large = "qwen3.5-9b"
	opts.Small = "qwen3.5-9b"
	return opts
}
