package ui

import "github.com/joshan-kana/vela/apps/tui/terminaltext"

func terminalText(raw string) string {
	return terminaltext.Text(raw)
}

func terminalLine(raw string) string {
	return terminaltext.Line(raw)
}
