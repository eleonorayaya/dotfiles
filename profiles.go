package main

import (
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
	"os"
)

const themeName = "monade"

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

func newShizuku() *shizuku.Builder {
	return shizuku.New(
		shizuku.WithStyles(styles.New(
			styles.WithTheme(themes.Moonblast),
			styles.WithWindowOpacity(90),
			styles.WithGaps(desktopGaps),
			styles.WithGapOverride("built-in retina", laptopGaps),
		)),
		shizuku.WithPrograms(
			git.New(gitOptions()),
			terminal.New(terminalOptions()),
			helix.New(helixOptions(false)),
			bat.New(),
			lsd.New(),
		),
		shizuku.WithProfile("coder",
			shizuku.WithAgents(
				claude.New(coderClaudeOptions()),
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
				aerospace.New(aerospaceOptions()),
				terminal.New(desktopTerminalOptions()),
				desktoppr.New(wallpaperOptions()),
				dock.New(),
				fastfetch.New(fastfetchOptions()),
				glow.New(glowOptions()),
				helix.New(helixOptions(true)),
				jankyborders.New(),
				kubernetes.New(k9sOptions()),
				notion.New(notion.Options{DisableClaudeMCP: true}),
				rex.New(rexOptions()),
				sfsymbols.New(),
				sketchybar.New(sketchybarOptions()),
				terminalbrowser.New(),
				terraform.New(),
				utena.New(utena.Options{}),
			),
			shizuku.WithAgents(
				claude.New(claudeOptions()),
				opencode.New(opencodeOptions()),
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
				sketchybar.New(sketchybarOptions("Mail", "Slack")),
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
				sketchybar.New(sketchybarOptions("Proton Mail", "Vesktop")),
				utena.New(utena.Options{ServerURL: os.Getenv("UTENA_SERVER_URL")}),
			),
			shizuku.WithAgents(
				claude.New(personalClaudeOptions()),
				opencode.New(personalOpenCodeOptions()),
			),
		),
	)
}
