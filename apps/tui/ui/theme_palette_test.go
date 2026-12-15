package ui

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/joshan-kana/vela/apps/tui/config"
)

func TestThemePaletteOptInAndTerminalDefault(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	path, err := config.ThemePath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	data := `{"bg":"#ffffff","text":"#101010","subtext":"#343434","violet":"#123abc","cyan":"#273fed","green":"#116622","yellow":"#f0a000","red":"#aa1133","surface":"#eeeeee","overlay":"#dddddd"}`
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { SetTheme("terminal") })
	if _, err := config.LoadConfig(); err != nil {
		t.Fatal(err)
	}
	SetTheme("terminal")
	if ColorSurface != "" || CurrentThemeName != "terminal" || ColorViolet != "5" {
		t.Fatalf("terminal palette not inherited: %s %s %s", ColorSurface, ColorViolet, CurrentThemeName)
	}
	SetTheme("teams")
	if ColorBg != "#1E1E1E" || CurrentThemeName != "teams" {
		t.Fatal("explicit theme unexpectedly overridden by unrelated theme file")
	}
	SetTheme("stylix")
	if ColorBg != "#ffffff" || ColorViolet != "#123abc" || CurrentThemeName != "stylix" {
		t.Fatalf("explicit palette not applied: %s %s %s", ColorBg, ColorViolet, CurrentThemeName)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	SetTheme("stylix")
	if ColorSurface != "" || CurrentThemeName != "terminal" {
		t.Fatal("missing optional palette did not fall back to terminal colors")
	}
}

func TestTerminalHintStylesUsePaletteWithoutExtraDimming(t *testing.T) {
	t.Cleanup(func() { SetTheme("terminal") })
	SetTheme("terminal")
	if StyleHelp.GetFaint() || StyleSubtext.GetFaint() {
		t.Fatal("terminal already owns the secondary color; extra dimming hides instructions")
	}
	if ColorBg != ThemeTerminal.Bg || ColorOverlay != ThemeTerminal.Overlay {
		t.Fatal("readability fix changed the user's dark terminal background")
	}
}

func TestLinearPaletteIsOptionalAndReversible(t *testing.T) {
	t.Cleanup(func() { SetTheme("terminal") })
	SetTheme("linear")
	if CurrentThemeName != "linear" || ColorBg != "#141516" ||
		ColorViolet != "#828FFF" || ColorCyan != "#7676FF" ||
		ColorSurface != "#1C1D1F" || ColorText != "#E5E5E6" {
		t.Fatalf("Linear theme did not apply its dark palette: %+v", ThemeLinear)
	}
	if got := StyleTitle.GetForeground(); got != lipgloss.Color(ColorViolet) {
		t.Fatal("the shared title style did not adopt the Linear accent")
	}
	SetTheme("terminal")
	if CurrentThemeName != "terminal" || ColorSurface != "" || ColorViolet != "5" {
		t.Fatal("switching back failed to restore terminal-native colours")
	}
}
