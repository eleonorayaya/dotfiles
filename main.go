package main

import (
	"fmt"
	"github.com/mole-squad/shizuku/pkg"
	"github.com/mole-squad/shizuku/programs/sketchybar"
	"github.com/mole-squad/shizuku/util"
	"github.com/spf13/cobra"
	"log/slog"
	"os"
	"os/exec"
)

const (
	sourceDir   = "~/.local/src/shizuku"
	releaseRepo = "eleonorayaya/dotfiles"
)

func main() {
	cmd := newShizuku().Command()

	cmd.AddCommand(updateCmd(), sketchybar.Command())

	if err := cmd.Execute(); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}

func updateCmd() *cobra.Command {
	var (
		branch      string
		fromRelease bool
	)

	cmd := &cobra.Command{
		Use:   "update",
		Short: "Update shizuku itself from the source checkout or the latest GitHub release (see 'upgrade' to upgrade packages)",
		RunE: func(cmd *cobra.Command, args []string) error {
			repoDir, err := util.NormalizeFilePath(sourceDir)
			if err != nil {
				return fmt.Errorf("failed to resolve source directory: %w", err)
			}

			if _, err := os.Stat(repoDir); fromRelease || os.IsNotExist(err) {
				slog.Info("updating from latest github release", "repo", releaseRepo)
				if err := pkg.SelfUpdate(releaseRepo, "shizuku"); err != nil {
					return fmt.Errorf("failed to update from release: %w", err)
				}
				slog.Info("update complete, run 'shizuku install' and 'shizuku sync' to apply changes")
				return nil
			}

			slog.Info("pulling latest changes", "branch", branch)
			if err := runExec(repoDir, "git", "fetch", "origin", branch); err != nil {
				return fmt.Errorf("failed to fetch: %w", err)
			}
			if err := runExec(repoDir, "git", "checkout", branch); err != nil {
				return fmt.Errorf("failed to checkout branch: %w", err)
			}
			if err := runExec(repoDir, "git", "pull", "origin", branch); err != nil {
				return fmt.Errorf("failed to pull latest changes: %w", err)
			}

			slog.Info("building and installing shizuku")
			if err := runExec(repoDir, "task", "install"); err != nil {
				return fmt.Errorf("failed to build and install: %w", err)
			}

			slog.Info("update complete, run 'shizuku install' and 'shizuku sync' to apply changes")
			return nil
		},
	}
	cmd.Flags().StringVarP(&branch, "branch", "b", "main", "Branch to pull from")
	cmd.Flags().BoolVar(&fromRelease, "from-release", false, "Download the latest release binary instead of building from source")
	return cmd
}

func runExec(dir, name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Dir = dir
	return cmd.Run()
}
