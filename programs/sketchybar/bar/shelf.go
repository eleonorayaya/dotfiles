package bar

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
)

const (
	tilePrefix       = "tile."
	tilesBracket     = "spaces"
	tileOuterPadding = itemPadding + 4
	tileInnerPadding = 2
	emptyTileGlyph   = "✦"
	tileNerdSize     = 19
	tileGlyphGap     = 6
)

type SpaceTiles struct {
	runner  Runner
	colors  Colors
	mu      sync.Mutex
	current map[string]bool
	known   map[string]bool
	last    lastValue
}

func NewSpaceTiles(runner Runner, colors Colors) *SpaceTiles {
	return &SpaceTiles{runner: runner, colors: colors}
}

func tileItem(ws string) string { return tilePrefix + ws }

func (t *SpaceTiles) Setup(ctx context.Context, b *Batch) error {
	addWorkspaceEvents(b)
	spaces, err := listWorkspaces(ctx, t.runner)
	if err != nil {
		slog.Warn("bar: list workspaces failed, retrying on next update", "error", err)
		return nil
	}
	t.known = map[string]bool{}
	for _, s := range spaces {
		t.known[s.Workspace] = true
	}
	slices.Reverse(spaces)
	members := []string{"--add", "bracket", tilesBracket}
	for i, s := range spaces {
		left, right := tileInnerPadding, tileInnerPadding
		if i == 0 {
			right = tileOuterPadding
		}
		if i == len(spaces)-1 {
			left = tileOuterPadding
		}
		members = append(members, tileItem(s.Workspace))
		b.Add(tileItem(s.Workspace), "right",
			"drawing=off",
			"icon.drawing=off",
			P("icon.font", fmt.Sprintf("%s:Regular:%d.0", nerdFont, tileNerdSize)),
			P("icon.padding_left", tileSize.pad),
			"icon.padding_right=0",
			P("label.font", largeAppFont),
			P("label.padding_left", tileSize.pad),
			P("label.padding_right", tileSize.pad),
			"background.drawing=on",
			P("background.color", transparent),
			P("background.height", tileSize.height),
			P("background.corner_radius", tileSize.radius),
			P("padding_left", left),
			P("padding_right", right),
			P("click_script", "aerospace workspace "+s.Workspace),
		)
		b.Listen(tileItem(s.Workspace), "mouse.entered", "mouse.exited")
	}
	b.Raw(members...)
	b.Set(tilesBracket, bracketIsland(t.colors, largeIsland)...)
	return nil
}

func (t *SpaceTiles) Events() []string {
	return []string{WorkspaceChangeEvent, WorkspaceMonitorChangeEvent, "front_app_switched", "space_windows_change", "display_change", "system_woke"}
}

func (t *SpaceTiles) Handle(ctx context.Context, ev Event, b *Batch) {
	var windows []aerospaceWindow
	var windowsErr error
	done := make(chan struct{})
	go func() {
		defer close(done)
		windows, windowsErr = listWindows(ctx, t.runner)
	}()
	spaces, err := listWorkspaces(ctx, t.runner)
	<-done
	if err != nil {
		slog.Warn("bar: list workspaces failed", "error", err)
		return
	}
	if windowsErr != nil {
		slog.Warn("bar: list windows failed", "error", windowsErr)
		return
	}
	spaces = slices.DeleteFunc(spaces, func(s aerospaceWorkspace) bool { return !t.known[s.Workspace] })
	rendered := &Batch{}
	current := renderTiles(rendered, t.colors, spaces, windows, ev.Env["FOCUSED_WORKSPACE"])
	t.mu.Lock()
	t.current = current
	t.mu.Unlock()
	if t.last.changed(strings.Join(rendered.Args(), "\x00")) {
		b.Raw(rendered.Args()...)
	}
}

func (t *SpaceTiles) Prefix() string {
	return tilePrefix
}

func (t *SpaceTiles) Click(ctx context.Context, ev Event, b *Batch) {
	ws := strings.TrimPrefix(ev.Name, tilePrefix)
	t.mu.Lock()
	current := t.current[ws]
	t.mu.Unlock()
	if current {
		return
	}
	fill := transparent
	if ev.Sender == "mouse.entered" {
		fill = t.colors.IslandBorder
	}
	b.Set(ev.Name, P("background.color", fill))
}

func (t *SpaceTiles) resetCache() {
	t.last.reset()
}

func renderTiles(b *Batch, c Colors, spaces []aerospaceWorkspace, windows []aerospaceWindow, focused string) map[string]bool {
	currents := map[string]bool{}
	apps, nerds := map[string][]string{}, map[string][]string{}
	for _, win := range windows {
		target, icon := apps, appIcon(win.AppName)
		if glyph, ok := nerdIcon(win.AppName); ok {
			target, icon = nerds, glyph
		}
		if !slices.Contains(target[win.Workspace], icon) {
			target[win.Workspace] = append(target[win.Workspace], icon)
		}
	}
	for _, s := range spaces {
		label := strings.Join(apps[s.Workspace], " ")
		nerd := strings.Join(nerds[s.Workspace], " ")
		occupied := label != "" || nerd != ""
		if !occupied {
			label = emptyTileGlyph
		}
		current := s.Visible || s.Workspace == focused
		currents[s.Workspace] = current
		fill, text := transparent, c.Text
		if current {
			fill, text = c.Hot, c.HotText
		}
		b.Set(tileItem(s.Workspace),
			onOff("drawing", current || occupied),
			P("display", s.Display),
			P("label", label),
			onOff("label.drawing", label != ""),
			P("icon", nerd),
			onOff("icon.drawing", nerd != ""),
			P("icon.padding_right", tilePad(label == "", tileGlyphGap)),
			P("label.padding_left", tilePad(nerd == "", 0)),
			P("background.color", fill),
			P("icon.color", text),
			P("label.color", text),
		)
	}
	return currents
}

func tilePad(edge bool, inner int) int {
	if edge {
		return tileSize.pad
	}
	return inner
}

func BottomItems(cfg Config, runner Runner) []Item {
	c := cfg.Colors
	return []Item{
		NewLayout(runner, cfg.Margin, cfg.MarginOverride, cfg.HideOnMonitor),
		NewPet(runner, c),
		NewSpaceTiles(runner, c),
	}
}
