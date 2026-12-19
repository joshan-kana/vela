package main

import (
	"fmt"
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/ui"
)

var version = "dev"

const command = "vela-tui"

func parseArguments(args []string) (target, info string, err error) {
	if len(args) == 0 {
		return "", "", nil
	}
	if len(args) > 1 {
		return "", "", fmt.Errorf("expected at most one issue ID or URL")
	}
	switch args[0] {
	case "-h", "--help", "help":
		return "", "help", nil
	case "-v", "--version", "version":
		return "", "version", nil
	}
	if strings.HasPrefix(args[0], "-") {
		return "", "", fmt.Errorf("unknown option %q", args[0])
	}
	if !ui.ValidIssueTarget(args[0]) {
		return "", "", fmt.Errorf("invalid issue ID or URL %q", args[0])
	}
	return args[0], "", nil
}

func printHelp() {
	fmt.Printf("%s - Terminal workspace for YouTrack and GitHub reviews.\n\n", command)
	fmt.Printf("Usage:\n  %s [<issue-id-or-url-or-pull-request>]\n  %s --help\n  %s --version\n\n", command, command, command)
	fmt.Printf("Examples:\n  %s             Open the dashboard\n  %s PROJ-123    Open an issue\n  %s org/repo#42  Review a pull request\n\n", command, command, command)
	fmt.Println("Flags:")
	fmt.Println("  -h, --help     Show this help message and exit")
	fmt.Println("  -v, --version  Show version information and exit")
}

func main() {
	target, info, err := parseArguments(os.Args[1:])
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\nTry '%s --help' for usage.\n", command, err, command)
		os.Exit(2)
	}
	switch info {
	case "help":
		printHelp()
		return
	case "version":
		fmt.Printf("%s version %s\n", command, version)
		return
	}

	app := ui.NewAppModel(target)
	p := tea.NewProgram(app, tea.WithAltScreen(), tea.WithMouseCellMotion())
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "❌ Application error: %v\n", err)
		os.Exit(1)
	}
}
