package ui

import (
	"strings"
	"unicode"

	"github.com/charmbracelet/x/ansi"
)

// Remote text must be sanitized before applying terminal styles. Preserve
// printable Unicode and multiline content, but reject injected terminal
// controls and directional overrides.
func terminalText(raw string) string {
	cleaned := ansi.Strip(raw)
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' {
			return r
		}
		if unicode.IsControl(r) || r >= '\u202a' && r <= '\u202e' ||
			r >= '\u2066' && r <= '\u2069' || r == '\u200e' || r == '\u200f' || r == '\u061c' {
			return '�'
		}
		return r
	}, cleaned)
}
func terminalLine(raw string) string {
	return strings.NewReplacer("\n", " ", "\r", " ", "\t", " ").Replace(terminalText(raw))
}
