package fastfetch

import (
	_ "embed"

	"github.com/mole-squad/shizuku/programs/fastfetch"
)

//go:embed contents/sylveon-pix-art-trans.png
var logoData []byte

func Logo() fastfetch.Logo {
	return fastfetch.Logo{Name: "sylveon-pix-art-trans.png", Data: logoData}
}
