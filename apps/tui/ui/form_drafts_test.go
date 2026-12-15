package ui

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

func TestIssueDraftRestoresTypedProjectFieldsWithoutCredentials(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	client := ytcli.NewClient()
	client.SetCredentials("https://youtrack-a.example.test", "secret-dont-store")
	choices := []ytcli.ChoiceField{
		{Name: "Workflow", IssueType: "StateIssueCustomField", ValueType: "state[1]", Options: []string{"Planned", "Review"}},
		{Name: "Area", IssueType: "MultiEnumIssueCustomField", ValueType: "enum[*]", Options: []string{"Backend", "Frontend"}, Multi: true},
		{Name: "Estimate", IssueType: "SimpleIssueCustomField", ValueType: "integer"},
	}
	m := newFormModel(client, nil)
	m.setupForm("EX")
	m.projects = []ytcli.Project{{ShortName: "EX", Name: "Example project"}}
	m.projectChoices = map[string][]ytcli.ChoiceField{"EX": choices}
	m.projectFieldsSeen = map[string]bool{"EX": true}
	m.prepareChoiceFields(nil)
	m.summaryInput.SetValue("Work still in progress")
	m.descTextArea.SetValue("Some unfinished Markdown")
	m.choiceSelected["Workflow"] = map[string]bool{"Review": true}
	m.choiceSelected["Area"] = map[string]bool{"Backend": true, "Frontend": true}
	m.scalarSelected["Estimate"] = "10"
	if err := m.persistDraft(); err != nil {
		t.Fatal(err)
	}
	var recovered issueFormDraft
	exists, err := loadDraft(client.AccountStorageKey(), "issue", "create:EX", &recovered)
	if err != nil || !exists {
		t.Fatalf("draft not saved: %v", err)
	}
	if recovered.Summary != "Work still in progress" || recovered.Scalars["Estimate"] != "10" {
		t.Fatalf("saved issue fields incomplete: %+v", recovered)
	}
	fresh := newFormModel(client, nil)
	fresh.setupForm("EX")
	fresh.projects = []ytcli.Project{{ShortName: "EX", Name: "Example project"}}
	fresh.projectChoices = map[string][]ytcli.ChoiceField{"EX": choices}
	fresh.projectFieldsSeen = map[string]bool{"EX": true}
	fresh.prepareChoiceFields(nil)
	fresh.applyPendingDraft()
	if !fresh.draftRestored || fresh.summaryInput.Value() != m.summaryInput.Value() ||
		fresh.descTextArea.Value() != m.descTextArea.Value() ||
		!fresh.choiceSelected["Area"]["Backend"] ||
		!fresh.choiceSelected["Area"]["Frontend"] ||
		fresh.scalarSelected["Estimate"] != "10" {
		t.Fatalf("draft recovery lost input: %+v", fresh.draftSnapshot())
	}
	if err := fresh.clearDraft(); err != nil {
		t.Fatal(err)
	}
	exists, err = loadDraft(client.AccountStorageKey(), "issue", "create:EX", &recovered)
	if err != nil || exists {
		t.Fatal("successful submit left draft behind")
	}
}

func TestDelayedDraftSaveIsCancelledAfterDiscard(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	client := ytcli.NewClient()
	client.SetCredentials("https://youtrack-a.example.test", "local-token")
	app := NewAppModel("")
	app.client = client
	app.form = newFormModel(client, nil)
	app.form.setupForm("EX")
	app.form.projects = []ytcli.Project{{ShortName: "EX"}}
	app.form.projectFieldsSeen = map[string]bool{"EX": true}
	app.form.summaryInput.SetValue("Work in progress")
	app.form.draftRevision = 7
	app.state = stateForm

	updated, _ := app.Update(issueDraftTick{Target: "create:EX", Revision: 7})
	app = updated.(AppModel)
	var saved issueFormDraft
	exists, err := loadDraft(client.AccountStorageKey(), "issue", "create:EX", &saved)
	if err != nil || !exists {
		t.Fatalf("draft ticker did not save input: %v", err)
	}
	app.form.draftDiscarded = true
	app.form.draftRevision++
	if err := app.form.clearDraft(); err != nil {
		t.Fatal(err)
	}
	updated, _ = app.Update(issueDraftTick{Target: "create:EX", Revision: 7})
	app = updated.(AppModel)
	exists, err = loadDraft(client.AccountStorageKey(), "issue", "create:EX", &saved)
	if err != nil || exists {
		t.Fatal("stale draft timer rewrote discarded work")
	}
	// Ordinary key navigation still works in form context without data writes.
	_, _ = app.Update(tea.KeyMsg{Type: tea.KeyTab})
}
