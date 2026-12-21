package data

import "github.com/mole-squad/shizuku/programs/aerospace"

func AerospaceOptions() aerospace.Options {
	return aerospace.Options{
		Keys: []aerospace.WorkspaceKey{
			{Key: "q", Workspace: "1", FocusFollows: true},
			{Key: "w", Workspace: "2", FocusFollows: true},
			{Key: "e", Workspace: "3", FocusFollows: true},
			{Key: "r", Workspace: "4", FocusFollows: true},
			{Key: "u", Workspace: "5", FocusFollows: true},
			{Key: "i", Workspace: "6", FocusFollows: true},
			{Key: "o", Workspace: "7", FocusFollows: true},
			{Key: "p", Workspace: "8", FocusFollows: true},
			{Key: "b", Workspace: "P"},
		},
		TermWorkspace: "T",
		TermMoveKey:   "t",
		Workspaces: []aerospace.AppWorkspace{
			{AppID: "com.superlogical.rex", Workspace: "T", FocusFollows: true},
			{AppID: "com.apple.finder", Workspace: "1"},
			{AppID: "com.google.Chrome", Workspace: "2"},
			{AppID: "org.mozilla.firefox", Workspace: "2"},
			{AppID: "dev.vencord.vesktop", Workspace: "3"},
			{AppID: "com.tinyspeck.slackmacgap", Workspace: "3"},
			{AppID: "us.zoom.xos", Workspace: "4", FocusFollows: true},
			{AppID: "md.obsidian", Workspace: "5"},
			{AppID: "notion.id", Workspace: "5"},
			{AppID: "com.TickTick.task.mac", Workspace: "6", FocusFollows: true},
			{AppID: "com.apple.mail", Workspace: "8"},
			{AppID: "ch.protonmail.desktop", Workspace: "8"},
		},
		Floating: []string{"com.apple.finder"},
		Monitors: []aerospace.WorkspaceMonitor{
			{Workspace: "T", Monitors: []string{"main"}},
			{Workspace: "1", Monitors: []string{"main"}},
			{Workspace: "4", Monitors: []string{"main"}},
			{Workspace: "5", Monitors: []string{"secondary", "main"}},
			{Workspace: "6", Monitors: []string{"secondary", "main"}},
			{Workspace: "7", Monitors: []string{"secondary", "main"}},
			{Workspace: "8", Monitors: []string{"secondary", "main"}},
		},
	}
}
