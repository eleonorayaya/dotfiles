package crush

import (
	"fmt"
	"path/filepath"

	"github.com/eleonorayaya/shizuku/styles"
	"github.com/eleonorayaya/shizuku/util"
)

const themeSlug = "shizuku"

func crushTheme(theme styles.Theme) map[string]any {
	c := theme.Colors
	p := c.Palette

	base := "charmtone-panther"
	if theme.Type == "light" {
		base = "rose-pine-dawn"
	}

	tint := func(color string, t float64) string { return util.MixHex(c.Surface, color, t) }

	tokens := map[string]string{
		"primary":             c.Primary,
		"secondary":           c.Secondary,
		"accent":              c.Accent,
		"keyword":             c.Keyword,
		"fg_base":             c.TextOnSurface,
		"fg_subtle":           c.TextOnSurfaceVariant,
		"fg_more_subtle":      util.MixHex(c.TextOnSurfaceVariant, c.TextOnSurfaceMuted, 0.5),
		"fg_most_subtle":      c.TextOnSurfaceMuted,
		"bg_base":             c.Surface,
		"bg_least_visible":    c.SurfaceVariant,
		"bg_less_visible":     c.SurfaceHighlight,
		"bg_most_visible":     c.SurfaceBorder,
		"on_primary":          c.TextOnPrimary,
		"separator":           c.SurfaceBorder,
		"destructive":         c.Error,
		"destructive_subtle":  p.BrightRed,
		"error":               c.Error,
		"warning":             c.Warning,
		"warning_subtle":      p.BrightYellow,
		"attention":           c.Warning,
		"busy":                p.Yellow,
		"info":                c.Info,
		"info_more_subtle":    tint(c.Info, 0.7),
		"info_most_subtle":    tint(c.Info, 0.5),
		"success":             c.Success,
		"success_more_subtle": tint(c.Success, 0.7),
		"success_most_subtle": tint(c.Success, 0.5),
		"diff_insert_fg":      c.Added,
		"diff_delete_fg":      c.Removed,
		"yolo":                c.Warning,
		"plan":                c.Tertiary,
		"plan_more_subtle":    tint(c.Tertiary, 0.4),
		"button":              c.Primary,
		"button_subtle":       c.SurfaceHighlight,
		"button_inactive":     c.SurfaceBorder,
		"button_hovered":      c.PrimaryVariant,
		"ansi_black":          p.Black,
		"ansi_red":            p.Red,
		"ansi_green":          p.Green,
		"ansi_yellow":         p.Yellow,
		"ansi_blue":           p.Blue,
		"ansi_magenta":        p.Magenta,
		"ansi_cyan":           p.Cyan,
		"ansi_white":          p.White,
		"ansi_bright_black":   p.BrightBlack,
		"ansi_bright_red":     p.BrightRed,
		"ansi_bright_green":   p.BrightGreen,
		"ansi_bright_yellow":  p.BrightYellow,
		"ansi_bright_blue":    p.BrightBlue,
		"ansi_bright_magenta": p.BrightMagenta,
		"ansi_bright_cyan":    p.BrightCyan,
		"ansi_bright_white":   p.BrightWhite,
	}

	out := map[string]any{"base": base}
	for token, color := range tokens {
		if color != "" {
			out[token] = color
		}
	}
	return out
}

func activeThemeConfig() map[string]any {
	return map[string]any{
		"options": map[string]any{
			"tui": map[string]any{
				"active_theme": themeSlug,
			},
		},
	}
}

func writeThemeFiles(outDir string, theme styles.Theme) (map[string]string, error) {
	files := map[string]string{}

	themeFile := filepath.Join("themes", themeSlug+".json")
	themePath := filepath.Join(outDir, "crush", themeFile)
	if err := util.WriteJSONMap(themePath, crushTheme(theme)); err != nil {
		return nil, fmt.Errorf("failed to write theme: %w", err)
	}
	files[themeFile] = themePath

	configPath := filepath.Join(outDir, "crush", "crush.json")
	if err := util.WriteJSONMap(configPath, activeThemeConfig()); err != nil {
		return nil, fmt.Errorf("failed to write theme config: %w", err)
	}
	files["crush.json"] = configPath

	return files, nil
}
