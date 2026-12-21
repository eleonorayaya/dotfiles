package main

import "github.com/mole-squad/shizuku/agents/opencode"

func personalOpenCodeOptions() opencode.Options {
	opts := opencodeOptions()
	opts.Provider = "homelab"
	opts.BaseURL = "{env:HOMELAB_LLM_URL}"
	opts.APIKey = "{env:HOMELAB_LLM_API_KEY}"
	opts.Large = "qwen3.5-9b"
	opts.Small = "qwen3.5-9b"
	opts.Context = 131072
	return opts
}

func opencodeOptions() opencode.Options {
	return opencode.Options{DeniedBashCommands: deniedBashCommands}
}
