package wallpaper

import "embed"

//go:embed all:contents
var Files embed.FS

const Default = "kiki-night.jpg"
