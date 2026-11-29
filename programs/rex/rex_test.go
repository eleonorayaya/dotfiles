package rex

import (
	"os"
	"strings"
	"testing"

	"github.com/eleonorayaya/shizuku/app"
	"github.com/eleonorayaya/shizuku/styles"
	"github.com/eleonorayaya/shizuku/styles/themes"
)

func generate(t *testing.T) *app.GenerateResult {
	t.Helper()
	ctx := &app.Context{
		OutDir: t.TempDir(),
		Styles: styles.New(styles.WithTheme(themes.Sylveon)),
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
	result := generate(t)
	theme := read(t, result.FileMap[themeFile])

	for _, want := range []string{
		"palette = 0=" + themes.Sylveon.Colors.Palette.Black + "\n",
		"palette = 15=" + themes.Sylveon.Colors.Palette.BrightWhite + "\n",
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

func TestGenerateWritesInitLua(t *testing.T) {
	result := generate(t)
	if _, ok := result.FileMap["init.lua"]; !ok {
		t.Fatal("expected init.lua in the generated files")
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
