package data

import "github.com/eleonorayaya/shizuku/agents/crush"

func CrushOptions() crush.Options {
	return crush.Options{}
}

func PersonalCrushOptions() crush.Options {
	opts := CrushOptions()
	opts.Provider = "homelab"
	opts.BaseURL = "$HOMELAB_LLM_URL"
	opts.APIKey = "$HOMELAB_LLM_API_KEY"
	opts.Large = "qwen3.5-9b"
	opts.Small = "qwen3.5-9b"
	return opts
}
