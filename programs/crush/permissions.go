package crush

func permissionsConfig() map[string]any {
	return map[string]any{
		"permissions": map[string]any{
			"safe_commands": []any{"task build", "task test", "task lint", "task fmt"},
		},
		"hooks": map[string]any{
			"PreToolUse": []any{
				map[string]any{
					"name":    "crush-permissions",
					"matcher": "^(edit|write|multiedit|bash)$",
					"command": "$HOME/.config/crush/hooks/crush-permissions.sh",
					"timeout": 5,
				},
			},
		},
	}
}
