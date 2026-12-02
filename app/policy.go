package app

// AgentPolicy is the agent-neutral part of what agentic coding tools may do.
// A command entry is a command: "PREFIX:*" means that prefix plus any
// arguments, and an entry without the suffix means exactly that command.
// Each agent translates it to its own syntax and drops what it cannot express.
type AgentPolicy struct {
	AllowedBashCommands []string
	DeniedBashCommands  []string
	UserMcpServers      map[string]map[string]any
}
