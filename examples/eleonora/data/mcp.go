package data

func McpServers() map[string]map[string]any {
	return map[string]map[string]any{
		"homeassistant": {
			"type": "http",
			"url":  "https://homeassistant.home.tennyson.io/api/hass_mcp",
			"headers": map[string]any{
				"Authorization": "Bearer ${HOMEASSISTANT_TOKEN}",
			},
		},
		"finance": {
			"type": "http",
			"url":  "https://${SURE_HOST}/mcp",
		},
		"zoo": {
			"type":    "stdio",
			"command": "uvx",
			"args":    []string{"zoo-mcp"},
		},
		"bambuddy-local": {
			"type":    "stdio",
			"command": "uvx",
			"args":    []string{"--with", "mcp==1.30.0", "bambuddy-mcp@0.2.0"},
			"env": map[string]any{
				"BAMBUDDY_URL":     "${BAMBUDDY_URL}",
				"BAMBUDDY_API_KEY": "${BAMBUDDY_API_KEY}",
			},
		},
	}
}
