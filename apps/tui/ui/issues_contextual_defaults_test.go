package ui

import (
	"reflect"
	"testing"

	"github.com/joshan-kana/vela/apps/tui/config"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

func columnNames(fields []issueField) []string {
	names := make([]string, 0, len(fields))
	for _, field := range fields {
		names = append(names, field.title)
	}
	return names
}

func TestDefaultColumnsUsePresentServerFieldsInsteadOfRepeatingProject(t *testing.T) {
	cfg := &config.Config{Fields: append([]string(nil), config.DefaultFields...), FieldsMode: "auto"}
	model := newIssuesModel(nil, cfg)
	model.width = 116
	model.height = 33
	model.issues = []ytcli.Issue{{
		IDReadable: "DEMO-1", Summary: "Investigate a timeout",
		Project: &ytcli.Project{ID: "p", ShortName: "DEMO"},
		CustomFields: []ytcli.CustomField{
			{Name: "Workflow", Type: "StateIssueCustomField", Value: map[string]any{"name": "In Progress"}},
			{Name: "Priority", Value: map[string]any{"name": "High"}},
			{Name: "Assignee", Value: map[string]any{"fullName": "Morgan Lee"}},
		},
		Updated: 1765890000000,
	}}
	model.updateTableRows()
	if got, want := columnNames(model.fields), []string{"ID", "Summary", "State", "Priority", "Assignee", "Updated"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("adaptive fields: %v, want %v", got, want)
	}
	if got, want := columnNames(model.visibleFields), []string{"ID", "Summary", "State", "Priority", "Assignee"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("wide triage columns: %v, want %v", got, want)
	}
	if !reflect.DeepEqual(cfg.Fields, config.DefaultFields) {
		t.Fatal("automatically chosen fields overwrote saved user preferences")
	}
	model.width = 76
	model.updateTableColumns()
	model.updateTableRows()
	if got, want := columnNames(model.visibleFields), []string{"ID", "Summary", "State"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("80-column view: %v, want %v", got, want)
	}
	model.width = 41
	model.updateTableColumns()
	model.updateTableRows()
	if got, want := columnNames(model.visibleFields), []string{"ID", "Summary"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("compact view: %v, want %v", got, want)
	}
}

func TestContextualColumnsHandleMixedProjectsAndAbsentWorkflow(t *testing.T) {
	cfg := &config.Config{Fields: append([]string(nil), config.DefaultFields...), FieldsMode: "auto"}
	model := newIssuesModel(nil, cfg)
	model.width = 116
	model.issues = []ytcli.Issue{
		{IDReadable: "ALPHA-1", Summary: "First", Project: &ytcli.Project{ShortName: "ALPHA"}},
		{IDReadable: "BETA-2", Summary: "Second", Project: &ytcli.Project{ShortName: "BETA"}},
	}
	model.updateTableRows()
	if got, want := columnNames(model.fields), []string{"ID", "Summary", "Project", "Updated"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("mixed-project fallback: %v, want %v", got, want)
	}
}

func TestCustomColumnPreferencesNeverGetReplacedBySmartDefaults(t *testing.T) {
	cfg := &config.Config{Fields: []string{"Summary", "ID", "Updated"}}
	model := newIssuesModel(nil, cfg)
	model.width = 116
	model.issues = []ytcli.Issue{{
		IDReadable: "DEMO-1", Summary: "Important", Project: &ytcli.Project{ShortName: "DEMO"},
		CustomFields: []ytcli.CustomField{{Name: "Workflow", Type: "StateIssueCustomField", Value: map[string]any{"name": "Open"}}},
	}}
	model.updateTableRows()
	if got := columnNames(model.fields); !reflect.DeepEqual(got, cfg.Fields) {
		t.Fatalf("user-configured order was changed: %v", got)
	}
}
