// Package terminaltext sanitizes untrusted text before it is rendered in the
// terminal. Remote issue content and local file metadata share the same rules.
package terminaltext

import (
	"strings"
	"unicode"

	"github.com/charmbracelet/x/ansi"
)

// Text preserves printable Unicode and multiline content, but rejects injected
// terminal controls and directional overrides.
func Text(raw string) string {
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

// Line sanitizes text for single-line display by replacing line breaks and
// tabs with spaces.
func Line(raw string) string {
	return strings.NewReplacer("\n", " ", "\r", " ", "\t", " ").Replace(Text(raw))
}
