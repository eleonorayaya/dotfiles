package main

import (
	"github.com/mole-squad/shizuku/programs/rex"
)

func rexOptions() rex.Options {
	return rex.Options{
		KeyForwards: []rex.KeyForward{
			{From: "cmd+b", To: "alt+b"},
			{From: "cmd+p", To: "alt+p"},
		},
		Settings: rex.Settings{
			Style:                "glass",
			Tint:                 true,
			ToolbarLayout:        "left",
			ToolbarVisibility:    "always_show",
			PaneDensity:          "comfortable",
			PaneHeaders:          "always_show",
			ActiveBorder:         true,
			ActiveBorderColor:    "accent",
			AppIcon:              "dock_and_menu_bar",
			NotificationPosition: "bottom_left",
			CopyOnSelect:         true,
			TerminalPalette:      true,
		},
	}
}
