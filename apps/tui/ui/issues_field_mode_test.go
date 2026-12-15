package ui

import (
	"reflect"
	"testing"

	"github.com/joshan-kana/vela/apps/tui/config"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

func TestExplicitDefaultColumnListIsNotAutoReplaced(t *testing.T) {
	for _, mode := range []string{"manual", ""} {
		cfg := &config.Config{Fields: append([]string(nil), config.DefaultFields...), FieldsMode: mode}
		m := newIssuesModel(nil, cfg)
		m.width = 116
		m.issues = []ytcli.Issue{{
			IDReadable: "DEMO-1", Summary: "Keep saved settings",
			Project: &ytcli.Project{ShortName: "DEMO"},
			CustomFields: []ytcli.CustomField{
				{Name: "Workflow", Type: "StateIssueCustomField", Value: map[string]any{"name": "Open"}},
				{Name: "Priority", Value: map[string]any{"name": "High"}},
			},
		}}
		m.updateTableRows()
		if got := columnNames(m.fields); !reflect.DeepEqual(got, config.DefaultFields) {
			t.Fatalf("manual mode %q replaced configured defaults with %v", mode, got)
		}
	}
}
