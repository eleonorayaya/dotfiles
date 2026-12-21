package main

import (
	"github.com/mole-squad/shizuku/programs/sketchybar"
)

func sketchybarOptions(badges ...string) sketchybar.Options {
	return sketchybar.Options{Badges: badges}
}
