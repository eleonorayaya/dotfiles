package main

import "github.com/mole-squad/shizuku/programs/aerospace"

const termWorkspace = "T"

var workspaceKeys = []aerospace.WorkspaceKey{
	{Key: "q", Workspace: "1", FocusFollows: true},
	{Key: "w", Workspace: "2", FocusFollows: true},
	{Key: "e", Workspace: "3", FocusFollows: true},
	{Key: "r", Workspace: "4", FocusFollows: true},
	{Key: "u", Workspace: "5", FocusFollows: true},
	{Key: "i", Workspace: "6", FocusFollows: true},
	{Key: "o", Workspace: "7", FocusFollows: true},
	{Key: "p", Workspace: "8", FocusFollows: true},
	{Key: "b", Workspace: "P"},
}

func moveCommand(workspace string, focusFollows bool) string {
	cmd := "move-node-to-workspace " + workspace
	if focusFollows {
		cmd += " --focus-follows-window"
	}
	return cmd
}

func termMode() aerospace.Mode {
	var focus, move []aerospace.Binding
	for _, k := range workspaceKeys {
		focus = append(focus, aerospace.Binding{
			Key:      "alt-" + k.Key,
			Commands: []string{"mode main", "workspace " + k.Workspace},
		})
		move = append(move, aerospace.Binding{
			Key:      "alt-shift-" + k.Key,
			Commands: []string{moveCommand(k.Workspace, k.FocusFollows)},
		})
	}
	move = append(move, aerospace.Binding{
		Key:      "alt-shift-t",
		Commands: []string{moveCommand(termWorkspace, true)},
	})

	return aerospace.Mode{
		Name: "term",
		Groups: [][]aerospace.Binding{
			{{Key: "alt-space", Commands: []string{"mode main", "workspace-back-and-forth"}}},
			focus,
			move,
			{
				{Key: "alt-tab", Commands: []string{"workspace-back-and-forth"}},
				{
					Key:       "alt-shift-tab",
					Commands:  []string{"move-workspace-to-monitor --wrap-around next", "exec-and-forget $triggerWorkspaceMonitorChange"},
					Multiline: true,
				},
			},
			{{Key: "alt-shift-semicolon", Commands: []string{"mode service"}}},
		},
	}
}

func aerospaceOptions() aerospace.Options {
	return aerospace.Options{
		Keys: workspaceKeys,
		Bindings: []aerospace.Binding{
			{Key: "alt-space", Commands: []string{"mode term", "workspace " + termWorkspace}},
		},
		BindingsAfterKeys: []aerospace.Binding{
			{Key: "alt-shift-t", Commands: []string{moveCommand(termWorkspace, true)}},
		},
		Modes: []aerospace.Mode{termMode()},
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
