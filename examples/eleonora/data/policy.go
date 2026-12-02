package data

import "github.com/eleonorayaya/shizuku/app"

func AgentPolicy() app.AgentPolicy {
	return app.AgentPolicy{
		AllowedBashCommands: []string{
			"brew --prefix:*",
			"npx nx:*",
		},
		DeniedBashCommands: []string{
			"aws",
			"aws:*",
		},
		UserMcpServers: McpServers(),
	}
}
