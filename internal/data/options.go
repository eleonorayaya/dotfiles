package data

import (
	_ "embed"

	"github.com/mole-squad/shizuku/programs/glow"
	"github.com/mole-squad/shizuku/programs/helix"
	"github.com/mole-squad/shizuku/programs/kubernetes"
	"github.com/mole-squad/shizuku/programs/rex"
	"github.com/mole-squad/shizuku/programs/sketchybar"
)

const ThemeName = "monade"

func HelixOptions(steel bool) helix.Options {
	return helix.Options{Steel: steel, ThemeName: ThemeName}
}

func GlowOptions() glow.Options {
	return glow.Options{ThemeName: ThemeName}
}

func KubernetesOptions() kubernetes.Options {
	return kubernetes.Options{
		K9s: kubernetes.K9sOptions{
			ScreenDumpDir: "/tmp/k9s-screens",
			RefreshRate:   2,
			ReadOnly:      true,
		},
	}
}

func SketchybarOptions(badges ...string) sketchybar.Options {
	return sketchybar.Options{Badges: badges}
}

func RexOptions() rex.Options {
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
