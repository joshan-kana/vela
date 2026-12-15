package ui

import (
	"errors"
	"fmt"
	tea "github.com/charmbracelet/bubbletea"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/joshan-kana/vela/apps/tui/config"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

func TestWelcomeKeepsConfigurationWarningAlongsideConnectionFailure(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	cfg, err := config.LoadLocalConfig()
	if err != nil {
		t.Fatal(err)
	}
	cfg.URL, cfg.Token = "https://fixture.example.test", "fixture-token"
	cfg.Actions = config.ActionsMap{"EX": {{Name: "Invalid", Shortcut: "x", Commands: []config.ActionCommand{{Type: "comment"}}}}}
	if err := config.SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	app := NewAppModel("")
	if !app.client.HasCredentials() || app.configurationError == "" {
		t.Fatal("initial configuration did not retain both credentials and warning")
	}
	app.welcome.err = errors.New("connection failed")
	app.welcome.checking = false
	for _, size := range [][2]int{{45, 16}, {80, 24}, {120, 35}} {
		app.welcome.width, app.welcome.height = size[0], size[1]
		view := stripAnsi(app.View())
		if !strings.Contains(view, "Configuration error:") || !strings.Contains(view, "connection failed") {
			t.Fatalf("%dx%d welcome failed to show both problems: %q", size[0], size[1], view)
		}
		if width, height := lipgloss.Width(app.View()), lipgloss.Height(app.View()); width > size[0] || height > size[1] {
			t.Fatalf("%dx%d welcome error view overflowed: %dx%d", size[0], size[1], width, height)
		}
	}
}

func TestWelcomeFormsAndServerChoicesFitCompactTerminals(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	client := ytcli.NewClient()
	for _, size := range [][2]int{{45, 16}, {80, 24}, {120, 35}} {
		form := newWelcomeModel(client, &config.Config{}, nil, "")
		form.width, form.height = size[0], size[1]
		form.checking = false
		view := form.View()
		if width, height := lipgloss.Width(view), lipgloss.Height(view); width > size[0] || height > size[1] {
			t.Fatalf("%dx%d login form overflowed: %dx%d\n%s", size[0], size[1], width, height, stripAnsi(view))
		}
		if !strings.Contains(stripAnsi(view), "Base URL:") || !strings.Contains(stripAnsi(view), "API Token:") {
			t.Fatalf("%dx%d login form lost required fields", size[0], size[1])
		}
		form.configErr = errors.New("invalid action")
		view = form.View()
		if !strings.Contains(stripAnsi(view), "Configuration error:") {
			t.Fatalf("%dx%d configuration warning disappeared from login", size[0], size[1])
		}
		if width, height := lipgloss.Width(view), lipgloss.Height(view); width > size[0] || height > size[1] {
			t.Fatalf("%dx%d login with configuration warning overflowed: %dx%d", size[0], size[1], width, height)
		}

		chooser := newWelcomeModel(client, &config.Config{}, nil, "")
		for i := 0; i < 24; i++ {
			chooser.servers = append(chooser.servers, config.ServerConfig{Name: fmt.Sprintf("Server %d", i), URL: "https://fixture.example"})
		}
		chooser.selectingServer = true
		chooser.selectedServerIndex = 23
		chooser.width, chooser.height = size[0], size[1]
		view = chooser.View()
		if width, height := lipgloss.Width(view), lipgloss.Height(view); width > size[0] || height > size[1] {
			t.Fatalf("%dx%d server chooser overflowed: %dx%d", size[0], size[1], width, height)
		}
		if !strings.Contains(stripAnsi(view), "Server 23") {
			t.Fatalf("%dx%d server chooser hid current selection", size[0], size[1])
		}
	}
}

func TestWelcomeServerChooserWithConfigurationWarningFitsAndKeepsSelection(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	client := ytcli.NewClient()
	for _, size := range [][2]int{{45, 16}, {80, 24}, {120, 35}} {
		chooser := newWelcomeModel(client, &config.Config{}, nil, "")
		for i := 0; i < 24; i++ {
			chooser.servers = append(chooser.servers, config.ServerConfig{Name: fmt.Sprintf("Server %d", i), URL: "https://fixture.example"})
		}
		chooser.selectingServer = true
		chooser.selectedServerIndex = 23
		chooser.configErr = errors.New("invalid action")
		chooser.width, chooser.height = size[0], size[1]
		view := chooser.View()
		if width, height := lipgloss.Width(view), lipgloss.Height(view); width > size[0] || height > size[1] {
			t.Fatalf("%dx%d warning and chooser overflowed: %dx%d", size[0], size[1], width, height)
		}
		if !strings.Contains(stripAnsi(view), "Configuration error:") || !strings.Contains(stripAnsi(view), "Server 23") {
			t.Fatalf("%dx%d warning or selected server was clipped", size[0], size[1])
		}
	}
}

// The URL stays a one-row, horizontally scrolling text input even after
// entering a value that is much longer than the bordered control.
func TestWelcomeURLStaysOnOneRowAcrossResizeAndEditing(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	app := NewAppModel("")
	longURL := "https://" + strings.Repeat("verylongcompany", 7) + ".youtrack.cloud"
	for _, size := range [][2]int{{45, 16}, {80, 24}, {45, 16}, {120, 35}} {
		next, _ := app.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		app = next.(AppModel)
		app.welcome.urlInput.SetValue(longURL)
		app.welcome.urlInput.CursorEnd()
		app.welcome.checking = false
		app.welcome.selectingServer = false
		inputWidth := app.welcome.urlInput.Width
		if inputWidth <= 0 || inputWidth >= size[0]-14 {
			t.Fatalf("%dx%d input viewport width=%d does not fit the frame", size[0], size[1], inputWidth)
		}
		view := app.View()
		if w, h := lipgloss.Width(view), lipgloss.Height(view); w != size[0] || h != size[1] {
			t.Fatalf("%dx%d rendered to %dx%d", size[0], size[1], w, h)
		}
		rows := strings.Split(stripAnsi(view), "\n")
		urlRow, tokenRow := -1, -1
		for index, line := range rows {
			if strings.Contains(line, "Base URL:") {
				urlRow = index
			}
			if strings.Contains(line, "API Token:") {
				tokenRow = index
			}
		}
		wantSeparation := 4
		if size[0] < 80 || size[1] < 24 {
			wantSeparation = 3
		}
		if tokenRow-urlRow != wantSeparation {
			t.Fatalf("%dx%d URL wrapped into token field, row separation %d rather than %d\n%s", size[0], size[1], tokenRow-urlRow, wantSeparation, stripAnsi(view))
		}
		// Verify the actual input model scrolls, not only the copied View.
		if !strings.Contains(stripAnsi(app.welcome.urlInput.View()), ".youtrack.cloud") {
			t.Fatalf("%dx%d textinput did not scroll to reveal its ending", size[0], size[1])
		}
		app.welcome.urlInput.CursorStart()
		if !strings.Contains(stripAnsi(app.welcome.urlInput.View()), "https://") {
			t.Fatalf("%dx%d cursor home did not reveal URL start", size[0], size[1])
		}
	}
}

func TestWelcomeErrorQuitAndContextualBackHelp(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	client := ytcli.NewClient()
	welcome := newWelcomeModel(client, &config.Config{}, nil, "")
	welcome.width, welcome.height = 45, 16
	welcome.err = errors.New("connection failed")
	if !strings.Contains(stripAnsi(welcome.View()), "q to quit") {
		t.Fatal("error message must advertise the quit key")
	}
	next, cmd := welcome.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("q")})
	if cmd == nil {
		t.Fatal("q on connection error did not request quit")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatalf("q on connection error returned %T, not QuitMsg", cmd())
	}
	if next.err == nil {
		t.Fatal("q unexpectedly dismissed error instead of exiting")
	}
	dismissed, command := welcome.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if dismissed.err != nil || command != nil {
		t.Fatal("Esc should dismiss the connection error without quitting")
	}
	welcome.err = nil
	if strings.Contains(stripAnsi(welcome.View()), "[Esc] Back") {
		t.Fatal("login form without saved servers advertises a nonexistent Back")
	}
	welcome.servers = []config.ServerConfig{{Name: "Saved", URL: "https://saved.example.test"}}
	if !strings.Contains(stripAnsi(welcome.View()), "[Esc] Back") {
		t.Fatal("login form with saved servers omits Back navigation")
	}
	next, command = welcome.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if !next.selectingServer || command != nil {
		t.Fatal("Esc did not navigate back to saved servers")
	}
}
