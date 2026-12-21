package data

import (
	"github.com/mole-squad/shizuku/app"
	"github.com/mole-squad/shizuku/programs/terminal"
)

func TerminalOptions() terminal.Options {
	return terminal.Options{
		Prompt: terminal.PromptOptions{FolderIcon: true, GitStatus: true, RootIndicator: true},
		Aliases: []app.Alias{
			{Name: "gsu", Command: "git status -uno"},
			{Name: "gittouch", Command: "git pull --rebase && git commit -m 'touch' --allow-empty && git push"},
			{Name: "c", Command: "clear"},
			{Name: "curltime", Command: "curl -o /dev/null -s -w 'Total: %{time_total}s\\n'"},
		},
	}
}

func DesktopTerminalOptions() terminal.Options {
	opts := TerminalOptions()
	opts.Aliases = append(opts.Aliases,
		app.Alias{Name: "md", Command: "glow"},
		app.Alias{Name: "tf", Command: "tofu"},
		app.Alias{Name: "tfmt", Command: "tofu fmt -recursive"},
	)
	return opts
}
