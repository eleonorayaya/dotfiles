package main

import (
	"debug/buildinfo"
	"fmt"
	"github.com/mole-squad/shizuku/pkg"
	"github.com/mole-squad/shizuku/programs/sketchybar"
	"github.com/spf13/cobra"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const (
	modulePath   = "github.com/eleonorayaya/dotfiles"
	releaseRepo  = "eleonorayaya/dotfiles"
	releaseAsset = "shizuku"
)

func main() {
	if err := newCommand().Execute(); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}

func newCommand() *cobra.Command {
	root := newShizuku().Command()
	root.Use = "dotfiles"
	for _, cmd := range root.Commands() {
		cmd.Short = strings.ReplaceAll(cmd.Short, "shizuku", "dotfiles")
	}
	root.AddCommand(updateCmd(), sketchybar.Command())
	return root
}

func updateCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "update",
		Short: "Update dotfiles itself (see 'upgrade' to upgrade packages)",
		Long: `Update dotfiles itself (see 'upgrade' to upgrade packages).

With go on PATH, runs go install ` + modulePath + `@latest,
which writes the dotfiles binary to Go's bin directory.
Without go, downloads the latest GitHub release over the running binary.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if _, err := exec.LookPath("go"); err != nil {
				slog.Info("go is not on PATH, updating from the latest github release", "repo", releaseRepo)
				if err := pkg.SelfUpdate(releaseRepo, releaseAsset); err != nil {
					return fmt.Errorf("failed to update from release: %w", err)
				}
			} else if err := goInstall(); err != nil {
				return err
			}

			slog.Info("update complete, run 'dotfiles install' and 'dotfiles sync' to apply changes")
			return nil
		},
	}
}

func goInstall() error {
	target := modulePath + "@latest"
	slog.Info("running go install", "target", target)
	install := exec.Command("go", "install", target)
	install.Stdout = os.Stdout
	install.Stderr = os.Stderr
	if err := install.Run(); err != nil {
		return fmt.Errorf("failed to go install %s: %w", target, err)
	}

	binDir, err := goBinDir()
	if err != nil {
		return err
	}
	path := filepath.Join(binDir, "dotfiles")
	info, err := buildinfo.ReadFile(path)
	if err != nil {
		return fmt.Errorf("failed to read the version of the installed binary: %w", err)
	}
	slog.Info("installed dotfiles", "version", info.Main.Version, "path", path)
	return nil
}

func goBinDir() (string, error) {
	out, err := exec.Command("go", "env", "GOBIN", "GOPATH").Output()
	if err != nil {
		return "", fmt.Errorf("failed to read GOBIN and GOPATH from go env: %w", err)
	}
	gobin, gopath, _ := strings.Cut(strings.TrimRight(string(out), "\r\n"), "\n")
	if gobin != "" {
		return gobin, nil
	}
	paths := filepath.SplitList(gopath)
	if len(paths) == 0 {
		return "", fmt.Errorf("failed to find go's bin directory: GOBIN and GOPATH are empty")
	}
	return filepath.Join(paths[0], "bin"), nil
}
