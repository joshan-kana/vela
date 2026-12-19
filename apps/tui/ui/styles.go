package ui

import (
	"encoding/json"
	"os"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/joshan-kana/vela/apps/tui/config"
)

// Theme represents the color palette values.
type Theme struct {
	Bg      string
	Text    string
	Subtext string
	Violet  string
	Cyan    string
	Green   string
	Yellow  string
	Red     string
	Surface string
	Overlay string
}

var (
	// ANSI palette entries inherit the active terminal theme; color 0-15
	// comes from the terminal rather than a bundled dark theme.
	ThemeTerminal = Theme{
		Bg: "0", Text: "", Subtext: "7", Violet: "5", Cyan: "6",
		Green: "2", Yellow: "3", Red: "1", Surface: "", Overlay: "8",
	}
	ThemeCatppuccin = Theme{
		Bg:      "#1E1E2E",
		Text:    "#CDD6F4",
		Subtext: "#A6ADC8",
		Violet:  "#CBA6F7", // Primary accent
		Cyan:    "#89B4FA", // Secondary accent
		Green:   "#A6E3A1", // Success
		Yellow:  "#F9E2AF", // Warning
		Red:     "#F38BA8", // Error
		Surface: "#313244", // Panel background
		Overlay: "#45475A", // Highlight border
	}

	ThemeLinear = Theme{
		Bg:      "#141516",
		Text:    "#E5E5E6",
		Subtext: "#9C9DA1",
		Violet:  "#828FFF",
		Cyan:    "#7676FF",
		Green:   "#54B48C",
		Yellow:  "#D6A65B",
		Red:     "#F2777A",
		Surface: "#1C1D1F",
		Overlay: "#35363B",
	}

	ThemeTeams = Theme{
		Bg:      "#1E1E1E",
		Text:    "#FFFFFF", // colWhite
		Subtext: "#888888", // colDimGray
		Violet:  "#00D75F", // colGreen (primary border/accent)
		Cyan:    "#00D7D7", // colCyan (secondary accent / selection)
		Green:   "#00D75F", // colGreen (success)
		Yellow:  "#FFD700", // colYellow (warning)
		Red:     "#FF4444", // colRed (error)
		Surface: "#202020", // Lighter dark for surface
		Overlay: "#303030", // colDarkGray (normal border)
	}
)

// By default, color values resolve against the user's terminal palette.
var (
	ColorBg          = ThemeTerminal.Bg
	ColorText        = ThemeTerminal.Text
	ColorSubtext     = ThemeTerminal.Subtext
	ColorViolet      = ThemeTerminal.Violet
	ColorCyan        = ThemeTerminal.Cyan
	ColorGreen       = ThemeTerminal.Green
	ColorYellow      = ThemeTerminal.Yellow
	ColorRed         = ThemeTerminal.Red
	ColorSurface     = ThemeTerminal.Surface
	ColorOverlay     = ThemeTerminal.Overlay
	CurrentThemeName = "terminal"
)

// Global Styles
var (
	StyleNormal = lipgloss.NewStyle().
			Foreground(lipgloss.Color(ColorText))

	StyleSubtext = lipgloss.NewStyle().
			Foreground(lipgloss.Color(ColorSubtext)).
			Faint(CurrentThemeName == "terminal")

	StyleTitle = lipgloss.NewStyle().
			Foreground(lipgloss.Color(ColorViolet)).
			Bold(true).
			MarginBottom(1)

	StyleHeader = lipgloss.NewStyle().
			Foreground(lipgloss.Color(ColorBg)).
			Background(lipgloss.Color(ColorViolet)).
			Padding(0, 1).
			Bold(true)

	StyleFocusBorder = lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(lipgloss.Color(ColorViolet)).
				Padding(0, 1)

	StyleNormalBorder = lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(lipgloss.Color(ColorOverlay)).
				Padding(0, 1)

	StyleSelected = lipgloss.NewStyle().
			Foreground(lipgloss.Color(ColorBg)).
			Background(lipgloss.Color(ColorCyan)).
			Bold(true)

	// Status Badges
	BadgeOpen = lipgloss.NewStyle().
			Foreground(lipgloss.Color(ColorCyan)).
			Bold(true)

	BadgeInProgress = lipgloss.NewStyle().
			Foreground(lipgloss.Color(ColorViolet)).
			Bold(true)

	BadgeDone = lipgloss.NewStyle().
			Foreground(lipgloss.Color(ColorGreen)).
			Bold(true)

	BadgeError = lipgloss.NewStyle().
			Foreground(lipgloss.Color(ColorRed)).
			Bold(true)

	BadgeWarning = lipgloss.NewStyle().
			Foreground(lipgloss.Color(ColorYellow)).
			Bold(true)

	StyleHelp = lipgloss.NewStyle().
			Foreground(lipgloss.Color(ColorSubtext)).
			Faint(CurrentThemeName == "terminal").
			Italic(true)

	StyleStatusMessage = lipgloss.NewStyle().
				Foreground(lipgloss.Color(ColorGreen)).
				Bold(true)

	StyleErrorMessage = lipgloss.NewStyle().
				Foreground(lipgloss.Color(ColorRed)).
				Bold(true)
)

// SetTheme updates color variables and reconstructs global styles.
func SetTheme(themeName string) {
	var t Theme
	switch strings.ToLower(themeName) {
	case "teams":
		t = ThemeTeams
		CurrentThemeName = "teams"
	case "catppuccin", "catppuccin-mocha":
		t = ThemeCatppuccin
		CurrentThemeName = "catppuccin"
	case "linear":
		t = ThemeLinear
		CurrentThemeName = "linear"
	case "stylix":
		t = ThemeTerminal
		CurrentThemeName = "terminal"
		if path, err := config.ThemePath(); err == nil {
			if content, err := os.ReadFile(path); err == nil {
				var palette Theme
				if json.Unmarshal(content, &palette) == nil && palette.Text != "" && palette.Cyan != "" {
					t = palette
					CurrentThemeName = "stylix"
				}
			}
		}
	default:
		t = ThemeTerminal
		CurrentThemeName = "terminal"
	}

	ColorBg = t.Bg
	ColorText = t.Text
	ColorSubtext = t.Subtext
	ColorViolet = t.Violet
	ColorCyan = t.Cyan
	ColorGreen = t.Green
	ColorYellow = t.Yellow
	ColorRed = t.Red
	ColorSurface = t.Surface
	ColorOverlay = t.Overlay

	// Reconstruct global styles
	StyleNormal = lipgloss.NewStyle().
		Foreground(lipgloss.Color(ColorText))

	StyleSubtext = lipgloss.NewStyle().
		Foreground(lipgloss.Color(ColorSubtext))

	StyleTitle = lipgloss.NewStyle().
		Foreground(lipgloss.Color(ColorViolet)).
		Bold(true).
		MarginBottom(1)

	StyleHeader = lipgloss.NewStyle().
		Foreground(lipgloss.Color(ColorBg)).
		Background(lipgloss.Color(ColorViolet)).
		Padding(0, 1).
		Bold(true)

	StyleFocusBorder = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(ColorViolet)).
		Padding(0, 1)

	StyleNormalBorder = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(ColorOverlay)).
		Padding(0, 1)

	StyleSelected = lipgloss.NewStyle().
		Foreground(lipgloss.Color(ColorBg)).
		Background(lipgloss.Color(ColorCyan)).
		Bold(true)

	BadgeOpen = lipgloss.NewStyle().
		Foreground(lipgloss.Color(ColorCyan)).
		Bold(true)

	BadgeInProgress = lipgloss.NewStyle().
		Foreground(lipgloss.Color(ColorViolet)).
		Bold(true)

	BadgeDone = lipgloss.NewStyle().
		Foreground(lipgloss.Color(ColorGreen)).
		Bold(true)

	BadgeError = lipgloss.NewStyle().
		Foreground(lipgloss.Color(ColorRed)).
		Bold(true)

	BadgeWarning = lipgloss.NewStyle().
		Foreground(lipgloss.Color(ColorYellow)).
		Bold(true)

	StyleHelp = lipgloss.NewStyle().
		Foreground(lipgloss.Color(ColorSubtext)).
		Italic(true)

	StyleStatusMessage = lipgloss.NewStyle().
		Foreground(lipgloss.Color(ColorGreen)).
		Bold(true)

	StyleErrorMessage = lipgloss.NewStyle().
		Foreground(lipgloss.Color(ColorRed)).
		Bold(true)
}

// GetStateBadge renders server-defined states without guessing their meaning
// from English labels. Resolution semantics come from YouTrack's fields.
func GetStateBadge(state string) string {
	return lipgloss.NewStyle().
		Foreground(lipgloss.Color(ColorText)).
		Bold(true).Render(state)
}
