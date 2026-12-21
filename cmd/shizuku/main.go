package main

import (
	"fmt"
	"log/slog"
	"os"
	"os/exec"

	"github.com/eleonorayaya/dotfiles/internal/data"
	logo "github.com/eleonorayaya/dotfiles/internal/fastfetch"
	"github.com/eleonorayaya/dotfiles/internal/wallpaper"
	shizuku "github.com/mole-squad/shizuku"
	"github.com/mole-squad/shizuku/agents/claude"
	"github.com/mole-squad/shizuku/agents/opencode"
	"github.com/mole-squad/shizuku/languages/golang"
	"github.com/mole-squad/shizuku/languages/python"
	"github.com/mole-squad/shizuku/languages/ruby"
	"github.com/mole-squad/shizuku/languages/rust"
	"github.com/mole-squad/shizuku/languages/swift"
	"github.com/mole-squad/shizuku/languages/typescript"
	"github.com/mole-squad/shizuku/languages/zig"
	"github.com/mole-squad/shizuku/pkg"
	"github.com/mole-squad/shizuku/programs/acli"
	"github.com/mole-squad/shizuku/programs/aerospace"
	"github.com/mole-squad/shizuku/programs/bat"
	"github.com/mole-squad/shizuku/programs/buildkite"
	"github.com/mole-squad/shizuku/programs/chrome"
	"github.com/mole-squad/shizuku/programs/datadog"
	"github.com/mole-squad/shizuku/programs/desktoppr"
	"github.com/mole-squad/shizuku/programs/dock"
	"github.com/mole-squad/shizuku/programs/fastfetch"
	"github.com/mole-squad/shizuku/programs/firefox"
	"github.com/mole-squad/shizuku/programs/git"
	"github.com/mole-squad/shizuku/programs/glow"
	"github.com/mole-squad/shizuku/programs/helix"
	"github.com/mole-squad/shizuku/programs/jankyborders"
	"github.com/mole-squad/shizuku/programs/kubernetes"
	"github.com/mole-squad/shizuku/programs/lsd"
	"github.com/mole-squad/shizuku/programs/mise"
	"github.com/mole-squad/shizuku/programs/notion"
	"github.com/mole-squad/shizuku/programs/protonpass"
	"github.com/mole-squad/shizuku/programs/protonvpn"
	"github.com/mole-squad/shizuku/programs/rex"
	"github.com/mole-squad/shizuku/programs/sfsymbols"
	"github.com/mole-squad/shizuku/programs/sketchybar"
	"github.com/mole-squad/shizuku/programs/terminal"
	"github.com/mole-squad/shizuku/programs/terminalbrowser"
	"github.com/mole-squad/shizuku/programs/terraform"
	"github.com/mole-squad/shizuku/programs/utena"
	"github.com/mole-squad/shizuku/programs/vesktop"
	"github.com/mole-squad/shizuku/styles"
	"github.com/mole-squad/shizuku/styles/themes"
	"github.com/mole-squad/shizuku/util"
	"github.com/spf13/cobra"
)

const (
	sourceDir   = "~/.local/src/shizuku"
	releaseRepo = "eleonorayaya/dotfiles"
)

var (
	desktopGaps = styles.Gaps{
		InnerHorizontal: 16,
		InnerVertical:   16,
		OuterLeft:       64,
		OuterBottom:     64,
		OuterTop:        64,
		OuterRight:      64,
	}
	laptopGaps = styles.Gaps{
		InnerHorizontal: 8,
		InnerVertical:   8,
		OuterLeft:       8,
		OuterBottom:     8,
		OuterTop:        8,
		OuterRight:      8,
	}
)

func main() {
	cmd := shizuku.New(
		shizuku.WithStyles(styles.New(
			styles.WithTheme(themes.Moonblast),
			styles.WithWindowOpacity(90),
			styles.WithGaps(desktopGaps),
			styles.WithGapOverride("built-in retina", laptopGaps),
		)),
		shizuku.WithPrograms(
			git.New(data.GitOptions()),
			terminal.New(data.TerminalOptions()),
			helix.New(data.HelixOptions(false)),
			bat.New(),
			lsd.New(),
		),
		shizuku.WithProfile("coder",
			shizuku.WithAgents(
				claude.New(data.CoderClaudeOptions()),
			),
		),
		shizuku.WithProfile("desktop",
			shizuku.WithLanguages(
				golang.New(),
				python.New(),
				rust.New(),
				typescript.New(),
			),
			shizuku.WithPrograms(
				aerospace.New(data.AerospaceOptions()),
				terminal.New(data.DesktopTerminalOptions()),
				desktoppr.New(desktoppr.Options{Wallpaper: wallpaper.Default, Files: wallpaper.Files}),
				dock.New(),
				fastfetch.New(fastfetch.Options{Logo: logo.Logo()}),
				glow.New(data.GlowOptions()),
				helix.New(data.HelixOptions(true)),
				jankyborders.New(),
				kubernetes.New(data.KubernetesOptions()),
				notion.New(notion.Options{DisableClaudeMCP: true}),
				rex.New(data.RexOptions()),
				sfsymbols.New(),
				sketchybar.New(data.SketchybarOptions()),
				terminalbrowser.New(),
				terraform.New(),
				utena.New(utena.Options{}),
			),
			shizuku.WithAgents(
				claude.New(data.ClaudeOptions()),
				opencode.New(data.OpenCodeOptions()),
			),
		),
		shizuku.WithProfile("work",
			shizuku.Extends("desktop"),
			shizuku.WithLanguages(
				ruby.New(),
			),
			shizuku.WithPrograms(
				acli.New(),
				buildkite.New(),
				chrome.New(),
				datadog.New(),
				mise.New(),
				sketchybar.New(data.SketchybarOptions("Mail", "Slack")),
				utena.New(utena.Options{ServerURL: "http://127.0.0.1:8484", SQLite: "~/utena/record.db"}),
			),
		),
		shizuku.WithProfile("personal",
			shizuku.Extends("desktop"),
			shizuku.WithLanguages(
				swift.New(),
				zig.New(),
			),
			shizuku.WithPrograms(
				firefox.New(),
				protonpass.New(),
				protonvpn.New(),
				vesktop.New(),
				notion.New(notion.Options{DisableClaudeMCP: false}),
				sketchybar.New(data.SketchybarOptions("Proton Mail", "Vesktop")),
				utena.New(utena.Options{ServerURL: os.Getenv("UTENA_SERVER_URL")}),
			),
			shizuku.WithAgents(
				claude.New(data.PersonalClaudeOptions()),
				opencode.New(data.PersonalOpenCodeOptions()),
			),
		),
	).Command()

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
