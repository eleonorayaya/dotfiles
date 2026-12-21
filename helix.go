package main

import (
	"github.com/mole-squad/shizuku/programs/helix"
)

func helixOptions(steel bool) helix.Options {
	return helix.Options{Steel: steel, ThemeName: themeName}
}
