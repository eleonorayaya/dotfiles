package rex

import (
	"os"
	"strings"
	"testing"

	"github.com/eleonorayaya/shizuku/app"
	"github.com/eleonorayaya/shizuku/styles"
	"github.com/eleonorayaya/shizuku/styles/themes"
)

func generate(t *testing.T, theme styles.Theme) *app.GenerateResult {
	t.Helper()
	ctx := &app.Context{
		OutDir: t.TempDir(),
		Styles: styles.New(styles.WithTheme(theme)),
	}

	result, err := New().Generate(ctx)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	return result
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("failed to read %s: %v", path, err)
	}
	return string(data)
}

func TestGenerateThemeUsesPalette(t *testing.T) {
	result := generate(t, themes.Sylveon)
	theme := read(t, result.FileMap["themes/sylveon"])

	for _, want := range []string{
		"palette = 0=" + themes.Sylveon.Colors.Palette.Black + "\n",
		"palette = 15=" + themes.Sylveon.Colors.Palette.BrightWhite + "\n",
		"background = " + themes.Sylveon.Colors.Surface + "\n",
		"foreground = " + themes.Sylveon.Colors.TextOnSurface + "\n",
	} {
		if !strings.Contains(theme, want) {
			t.Errorf("expected theme to contain %q", want)
		}
	}
	if strings.Contains(theme, "<no value>") {
		t.Error("expected every theme color to be set")
	}
}

func TestGenerateSettingsFollowThemeType(t *testing.T) {
	for _, tc := range []struct {
		theme styles.Theme
		want  []string
		deny  []string
	}{
		{themes.Sylveon, []string{`scheme"] = "light"`, `themes.light.palette"] = "sylveon"`}, []string{"dark"}},
		{themes.Moonblast, []string{`scheme"] = "dark"`, `themes.dark.palette"] = "moonblast"`}, []string{"light", "heliotrope"}},
	} {
		result := generate(t, tc.theme)
		if _, ok := result.FileMap["themes/"+tc.theme.Name]; !ok {
			t.Errorf("%s: expected a theme file named after the theme", tc.theme.Name)
		}
		settings := read(t, result.FileMap[settingsFile])
		for _, w := range tc.want {
			if !strings.Contains(settings, w) {
				t.Errorf("%s: expected settings to contain %q", tc.theme.Name, w)
			}
		}
		for _, w := range tc.deny {
			if strings.Contains(settings, w) {
				t.Errorf("%s: expected settings not to contain %q", tc.theme.Name, w)
			}
		}
	}
}

func TestAppClientsKeepsConnectedApps(t *testing.T) {
	data := []byte(`{"clients":[
		{"client_id":"client:a","connection_state":"connected","info":{"kind":"app"}},
		{"client_id":"client:b","connection_state":"connected","info":{"kind":"cli"}},
		{"client_id":"client:c","connection_state":"connected"},
		{"client_id":"client:d","connection_state":"disconnected","info":{"kind":"app"}},
		{"client_id":"client:e","connection_state":"connected","info":{"kind":"app"}}
	]}`)

	ids, err := appClients(data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if strings.Join(ids, ",") != "client:a,client:e" {
		t.Errorf("expected connected app clients, got %v", ids)
	}
}
