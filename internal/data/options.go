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
	return sketchybar.Options{Badges: badges, Pet: true, Kaomoji: true}
}

func RexOptions() rex.Options {
	return rex.Options{
		KeyForwards: []rex.KeyForward{
			{From: "cmd+b", To: "alt+b"},
			{From: "cmd+p", To: "alt+p"},
		},
		Settings: []rex.Setting{
			{Key: "interface.appearance.style", Value: "glass"},
			{Key: "interface.appearance.tint", Value: true},
			{Key: "interface.toolbar.layout", Value: "left"},
			{Key: "interface.toolbar.auto_hide_toolbar", Value: "always_show"},
			{Key: "interface.panes.density", Value: "comfortable"},
			{Key: "interface.panes.headers", Value: "always_show"},
			{Key: "interface.active_panes.active_border", Value: true},
			{Key: "interface.active_panes.active_border_color", Value: "accent"},
			{Key: "interface.app_icon.show_app_icon", Value: "dock_and_menu_bar"},
			{Key: "notifications.overview.position", Value: "bottom_left"},
			{Key: "terminal.selection.copy_on_select", Value: true},
			{Key: "terminal.colors.palette", Value: true},
		},
	}
}
