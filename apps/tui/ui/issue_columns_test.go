package ui

import (
	"testing"

	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

func TestIssueColumnsRespectServerFieldSchema(t *testing.T) {
	issue := ytcli.Issue{CustomFields: []ytcli.CustomField{
		{Name: "Workflow", Type: "StateIssueCustomField", Value: map[string]any{"name": "Review"}},
		{Name: "Assignee", Value: map[string]any{"fullName": "A. Person", "login": "person"}},
		{Name: "Priority", Value: map[string]any{"name": "Urgent"}},
	}}
	for _, test := range []struct{ column, want string }{
		{"State", "Review"},
		{"Assignee", "A. Person"},
		{"Priority", "Urgent"},
	} {
		if got := issueColumn(test.column).value(issue); got != test.want {
			t.Errorf("column %s: got %q, want %q", test.column, got, test.want)
		}
	}
}
