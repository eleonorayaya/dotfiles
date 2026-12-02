package utena

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/eleonorayaya/shizuku/util"
)

const (
	postgresLabel = "sh.shizuku.utena-postgres"
	serverLabel   = "sh.shizuku.utena-server"

	postgresPort = "5433"
	serverListen = "127.0.0.1:7400"
	databaseURL  = "postgres://utena@localhost:5433/utena?sslmode=disable"

	bootstrapAttempts   = 20
	bootstrapRetryDelay = 250 * time.Millisecond
)

type launchctl interface {
	loaded(label string) bool
	bootout(label string)
	bootstrap(plistPath string) error
	kickstart(label string) error
}

type realLaunchctl struct{}

func (realLaunchctl) domain() string {
	return "gui/" + strconv.Itoa(os.Getuid())
}

func (r realLaunchctl) loaded(label string) bool {
	return exec.Command("launchctl", "print", r.domain()+"/"+label).Run() == nil
}

func (r realLaunchctl) bootout(label string) {
	exec.Command("launchctl", "bootout", r.domain()+"/"+label).Run()
}

func (r realLaunchctl) bootstrap(plistPath string) error {
	out, err := exec.Command("launchctl", "bootstrap", r.domain(), plistPath).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func (r realLaunchctl) kickstart(label string) error {
	out, err := exec.Command("launchctl", "kickstart", "-k", r.domain()+"/"+label).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

type agent struct {
	label string
	args  []string
	env   [][2]string
	log   string
}

func (a agent) plist() []byte {
	esc := func(s string) string {
		var b bytes.Buffer
		xml.EscapeText(&b, []byte(s))
		return b.String()
	}
	var b bytes.Buffer
	fmt.Fprintf(&b, `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>%s</string>
	<key>ProgramArguments</key>
	<array>
`, esc(a.label))
	for _, arg := range a.args {
		fmt.Fprintf(&b, "\t\t<string>%s</string>\n", esc(arg))
	}
	b.WriteString("\t</array>\n")
	if len(a.env) > 0 {
		b.WriteString("\t<key>EnvironmentVariables</key>\n\t<dict>\n")
		for _, kv := range a.env {
			fmt.Fprintf(&b, "\t\t<key>%s</key>\n\t\t<string>%s</string>\n", esc(kv[0]), esc(kv[1]))
		}
		b.WriteString("\t</dict>\n")
	}
	fmt.Fprintf(&b, `	<key>RunAtLoad</key>
	<true/>
	<key>KeepAlive</key>
	<true/>
	<key>StandardOutPath</key>
	<string>%s</string>
	<key>StandardErrorPath</key>
	<string>%s</string>
</dict>
</plist>
`, esc(a.log), esc(a.log))
	return b.Bytes()
}

func postgresAgent(home, postgresPath string) agent {
	return agent{
		label: postgresLabel,
		args: []string{
			postgresPath,
			"-D", filepath.Join(home, "utena", "record", "pg"),
			"-p", postgresPort,
			"-h", "localhost",
			"-k", filepath.Join(home, "utena", "record"),
		},
		log: filepath.Join(home, "Library", "Logs", "utena-record-postgres.log"),
	}
}

func utenaBinary(home string) string {
	return filepath.Join(home, "go", "bin", "utena")
}

func serverAgent(home string) agent {
	return agent{
		label: serverLabel,
		args:  []string{utenaBinary(home), "server", "--listen", serverListen},
		env:   [][2]string{{"UTENA_DATABASE_URL", databaseURL}},
		log:   filepath.Join(home, "Library", "Logs", "utena-record-server.log"),
	}
}

func (a *App) syncRecordService() error {
	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("failed to find home dir: %w", err)
	}
	if err := util.EnsureDirExists(filepath.Join(home, "Library", "LaunchAgents")); err != nil {
		return err
	}
	if err := util.EnsureDirExists(filepath.Join(home, "Library", "Logs")); err != nil {
		return err
	}

	var agents []agent
	if postgresPath, err := a.lookPath("postgres"); err != nil {
		slog.Warn("postgres not found, skipping the utena record database agent", "error", err)
	} else {
		agents = append(agents, postgresAgent(home, postgresPath))
	}
	if _, err := os.Stat(utenaBinary(home)); err != nil {
		slog.Warn("utena is not installed, skipping the utena record server agent", "path", utenaBinary(home))
	} else {
		agents = append(agents, serverAgent(home))
	}

	for _, ag := range agents {
		if err := a.syncAgent(home, ag); err != nil {
			return err
		}
	}
	return nil
}

func (a *App) syncAgent(home string, ag agent) error {
	plistPath := filepath.Join(home, "Library", "LaunchAgents", ag.label+".plist")
	plist := ag.plist()
	if current, err := os.ReadFile(plistPath); err == nil && bytes.Equal(current, plist) && a.launchctl.loaded(ag.label) {
		return nil
	} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("failed to read %s: %w", plistPath, err)
	}
	if err := os.WriteFile(plistPath, plist, 0o644); err != nil {
		return fmt.Errorf("failed to write %s: %w", plistPath, err)
	}

	a.launchctl.bootout(ag.label)
	var lastErr error
	for range bootstrapAttempts {
		err := a.launchctl.bootstrap(plistPath)
		if err == nil {
			return nil
		}
		lastErr = err
		time.Sleep(a.retryDelay)
	}
	return fmt.Errorf("failed to start %s: %w", ag.label, lastErr)
}

func (a *App) restartServer() error {
	if !a.options.RecordService || !a.launchctl.loaded(serverLabel) {
		return nil
	}
	if err := a.launchctl.kickstart(serverLabel); err != nil {
		return fmt.Errorf("failed to restart %s: %w", serverLabel, err)
	}
	return nil
}
