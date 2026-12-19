package ui

import (
	"fmt"
	"runtime"
	"strings"
)

// splitCommand parses a configured command string without invoking a shell.
// Single and double quotes group whitespace, and a quoted empty string remains
// an explicit argument. Backslashes are literal outside double quotes so
// Windows paths survive; inside double quotes they escape a quote or backslash.
func splitCommand(command string) ([]string, error) {
	var args []string
	var current strings.Builder
	inArg := false
	quote := rune(0)
	escaped := false

	for _, r := range command {
		if quote == '"' && r == '\\' && !escaped {
			escaped = true
			continue
		}
		if escaped {
			if r != '"' && r != '\\' {
				current.WriteRune('\\')
			}
			current.WriteRune(r)
			escaped = false
			inArg = true
			continue
		}
		if quote != 0 {
			if r == quote {
				quote = 0
			} else {
				current.WriteRune(r)
			}
			inArg = true
			continue
		}
		switch r {
		case '\'', '"':
			quote = r
			inArg = true
		case ' ', '\t', '\n', '\r':
			if inArg {
				args = append(args, current.String())
				current.Reset()
				inArg = false
			}
		default:
			current.WriteRune(r)
			inArg = true
		}
	}
	if escaped {
		current.WriteRune('\\')
		inArg = true
	}
	if quote != 0 {
		return nil, fmt.Errorf("unterminated %c quote", quote)
	}
	if inArg {
		args = append(args, current.String())
	}
	return args, nil
}

func defaultEditorCommand() string {
	if runtime.GOOS == "windows" {
		return "notepad"
	}
	return "vim"
}
