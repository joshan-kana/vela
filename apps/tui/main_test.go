package main

import "testing"

func TestParseArguments(t *testing.T) {
	tests := []struct {
		name   string
		args   []string
		target string
		info   string
		bad    bool
	}{
		{name: "dashboard"},
		{name: "issue ID", args: []string{"PROJ-123"}, target: "PROJ-123"},
		{name: "issue URL", args: []string{"https://youtrack.example/issue/PROJ-123"}, target: "https://youtrack.example/issue/PROJ-123"},
		{name: "short help", args: []string{"-h"}, info: "help"},
		{name: "long help", args: []string{"--help"}, info: "help"},
		{name: "help subcommand", args: []string{"help"}, info: "help"},
		{name: "short version", args: []string{"-v"}, info: "version"},
		{name: "long version", args: []string{"--version"}, info: "version"},
		{name: "version subcommand", args: []string{"version"}, info: "version"},
		{name: "unknown option", args: []string{"--something"}, bad: true},
		{name: "invalid issue target", args: []string{"PROJ-123?query=abc"}, bad: true},
		{name: "invalid URL target", args: []string{"https://youtrack.example/projects/PROJ"}, bad: true},
		{name: "extra targets", args: []string{"PROJ-123", "PROJ-456"}, bad: true},
		{name: "extra option", args: []string{"PROJ-123", "--version"}, bad: true},
		{name: "extra help argument", args: []string{"--help", "PROJ-123"}, bad: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			target, info, err := parseArguments(tt.args)
			if (err != nil) != tt.bad {
				t.Fatalf("parseArguments(%v) error = %v, want bad = %t", tt.args, err, tt.bad)
			}
			if !tt.bad && (target != tt.target || info != tt.info) {
				t.Fatalf("parseArguments(%v) = (%q, %q), want (%q, %q)", tt.args, target, info, tt.target, tt.info)
			}
		})
	}
}
