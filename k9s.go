package main

import (
	"github.com/mole-squad/shizuku/programs/kubernetes"
)

func k9sOptions() kubernetes.Options {
	return kubernetes.Options{
		K9s: kubernetes.K9sOptions{
			ScreenDumpDir: "/tmp/k9s-screens",
			RefreshRate:   2,
			ReadOnly:      true,
		},
	}
}
