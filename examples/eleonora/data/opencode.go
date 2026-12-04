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
	return opencode.Options{DeniedBashCommands: deniedBashCommands}
}
