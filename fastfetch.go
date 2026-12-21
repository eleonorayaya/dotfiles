package main

import (
	_ "embed"

	"github.com/mole-squad/shizuku/programs/fastfetch"
)

//go:embed assets/sylveon-pix-art-trans.png
var fastfetchLogo []byte

func fastfetchOptions() fastfetch.Options {
	return fastfetch.Options{Logo: fastfetch.Logo{Name: "sylveon-pix-art-trans.png", Data: fastfetchLogo}}
}
