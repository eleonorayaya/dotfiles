package crush

import (
	"testing"

	"github.com/eleonorayaya/shizuku/styles"
	"github.com/eleonorayaya/shizuku/styles/themes"
)

func TestCrushThemeMapsColors(t *testing.T) {
	theme := styles.Theme{Name: "test", Type: "light", Colors: styles.ThemeColors{
		Primary: "#a80848",
		Surface: "#ffffff",
		Info:    "#000000",
	}}

	ct := crushTheme(theme)

	if ct["base"] != "rose-pine-dawn" {
		t.Errorf("expected rose-pine-dawn base, got %v", ct["base"])
	}
	if ct["primary"] != "#a80848" {
		t.Errorf("expected primary, got %v", ct["primary"])
	}
	if ct["bg_base"] != "#ffffff" {
		t.Errorf("expected bg_base from surface, got %v", ct["bg_base"])
	}
	if ct["info_most_subtle"] != "#808080" {
		t.Errorf("expected info_most_subtle blended from surface, got %v", ct["info_most_subtle"])
	}
	if _, ok := ct["secondary"]; ok {
		t.Error("expected empty colors to be omitted")
	}
}

func TestCrushThemeDefaultsToDarkBase(t *testing.T) {
	ct := crushTheme(styles.Theme{Type: "dark"})

	if ct["base"] != "charmtone-panther" {
		t.Errorf("expected charmtone-panther base, got %v", ct["base"])
	}
}

func TestCrushThemeOmitsInvalidColors(t *testing.T) {
	for name, theme := range map[string]styles.Theme{"sylveon": themes.Sylveon} {
		ct := crushTheme(theme)
		for token, value := range ct {
			if value == "" {
				t.Errorf("%s: token %s is empty", name, token)
			}
		}
	}
}
