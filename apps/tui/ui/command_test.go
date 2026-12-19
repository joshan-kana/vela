package ui

import (
	"reflect"
	"testing"
)

func TestSplitCommand(t *testing.T) {
	tests := []struct {
		name    string
		command string
		want    []string
		bad     bool
	}{
		{name: "empty", command: ""},
		{name: "plain", command: "firefox --new-window", want: []string{"firefox", "--new-window"}},
		{name: "double quoted path", command: `code "/tmp/my project/file.md"`, want: []string{"code", "/tmp/my project/file.md"}},
		{name: "single quoted", command: `git commit -m 'two words'`, want: []string{"git", "commit", "-m", "two words"}},
		{name: "windows path", command: `C:\Program Files\app.exe --flag`, want: []string{`C:\Program`, `Files\app.exe`, "--flag"}},
		{name: "quoted windows path", command: `"C:\Program Files\app.exe" --flag`, want: []string{`C:\Program Files\app.exe`, "--flag"}},
		{name: "escaped quote", command: `editor -c "say \"hi\""`, want: []string{"editor", "-c", `say "hi"`}},
		{name: "empty quoted argument", command: `cmd "" next`, want: []string{"cmd", "", "next"}},
		{name: "unterminated", command: `cmd "open`, bad: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := splitCommand(tt.command)
			if (err != nil) != tt.bad {
				t.Fatalf("splitCommand(%q) error = %v, want bad = %t", tt.command, err, tt.bad)
			}
			if !tt.bad && !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("splitCommand(%q) = %#v, want %#v", tt.command, got, tt.want)
			}
		})
	}
}

func TestValidIssueTarget(t *testing.T) {
	tests := []struct {
		target string
		valid  bool
	}{
		{target: "PROJ-123", valid: true},
		{target: "mixed-17", valid: true},
		{target: "https://youtrack.example.com/issue/PROJ-123", valid: true},
		{target: "http://localhost:8080/projects/PROJ/issues/PROJ-9", valid: true},
		{target: "https://youtrack.example.com/issue/PROJ-123?query=abc#hash", valid: true},
		{target: "PROJ-123?query=abc", valid: false},
		{target: "PROJ-123/extra", valid: false},
		{target: "https://youtrack.example.com/projects/PROJ", valid: false},
		{target: "/issue/PROJ-123", valid: false},
		{target: "not-an-issue", valid: false},
	}
	for _, tt := range tests {
		if got := ValidIssueTarget(tt.target); got != tt.valid {
			t.Errorf("ValidIssueTarget(%q) = %t, want %t", tt.target, got, tt.valid)
		}
	}
}
