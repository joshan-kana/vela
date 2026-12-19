package ui

import (
	"testing"

	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

func TestSchemaFilterIgnoresOldCompletionAfterSameProjectReopen(t *testing.T) {
	m := newIssuesModel(nil, nil)
	// A request for a project in the first picker has not returned yet.
	m.schemaFilterOpen = true
	m.schemaFilterProject = "EX"
	m.schemaFilterStage = "loading"
	m.schemaFilterRequest = 1
	// The user closed the picker and opened the same project again.
	m.schemaFilterRequest = 2
	previous := issueFilterFieldsMsg{
		Project: "EX", Request: 1, Fields: []ytcli.ChoiceField{{Name: "Obsolete"}},
	}
	next, _ := m.Update(previous)
	if next.schemaFilterStage != "loading" || len(next.schemaFilterFields) != 0 {
		t.Fatalf("previous dialog response escaped into new dialog: %+v", next.schemaFilterFields)
	}
	current := issueFilterFieldsMsg{
		Project: "EX", Request: 2, Fields: []ytcli.ChoiceField{{Name: "Current"}},
	}
	next, _ = next.Update(current)
	if next.schemaFilterStage != "fields" || len(next.schemaFilterFields) != 1 ||
		next.schemaFilterFields[0].Name != "Current" {
		t.Fatalf("current dialog did not receive its own data: %+v", next.schemaFilterFields)
	}
}
