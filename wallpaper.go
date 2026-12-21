package main

import (
	"embed"
	"fmt"
	"io/fs"
	"testing/fstest"

	"github.com/mole-squad/shizuku/programs/desktoppr"
)

//go:embed assets/wallpapers
var wallpaperImages embed.FS

const defaultWallpaper = "kiki-night.jpg"

func wallpaperOptions() desktoppr.Options {
	return desktoppr.Options{Wallpaper: defaultWallpaper, Files: wallpaperContents()}
}

func wallpaperContents() fs.FS {
	files := fstest.MapFS{}
	entries, err := fs.ReadDir(wallpaperImages, "assets/wallpapers")
	if err != nil {
		panic(fmt.Errorf("read embedded wallpapers: %w", err))
	}
	for _, e := range entries {
		data, err := wallpaperImages.ReadFile("assets/wallpapers/" + e.Name())
		if err != nil {
			panic(fmt.Errorf("read embedded wallpaper %s: %w", e.Name(), err))
		}
		files["contents/"+e.Name()] = &fstest.MapFile{Data: data}
	}
	return files
}
