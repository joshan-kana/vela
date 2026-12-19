package ui

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

func TestPreviousFormSessionCannotCompleteCurrentForm(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	form := newFormModel(nil, nil)
	_ = form.setupForm("FIRST")
	oldGeneration := form.generation

	_ = form.setupForm("SECOND")
	form.loading = true
	currentGeneration := form.generation
	var cmd tea.Cmd
	form, cmd = form.Update(formSubmittedMsg{generation: oldGeneration, issueID: "FIRST-9"})
	if cmd != nil || !form.loading || form.completedIssueID != "" {
		t.Fatalf("stale submission mutated the current form: %+v", form)
	}
	form, cmd = form.Update(projectsLoadedMsg{
		generation: oldGeneration,
		projects:   []ytcli.Project{{ShortName: "FIRST"}},
	})
	if cmd != nil || len(form.projects) != 0 {
		t.Fatal("old project list replaced the new form's projects")
	}
	form, cmd = form.Update(usersLoadedMsg{
		generation: currentGeneration, projectCode: "FIRST",
		users: []ytcli.User{{Login: "wrong-account"}},
	})
	if cmd != nil || len(form.allUsers) != 0 {
		t.Fatal("another project's users replaced current suggestions")
	}
	form, cmd = form.Update(projectFieldsLoadedMsg{
		generation: oldGeneration, project: "FIRST",
		fields: []ytcli.ChoiceField{{Name: "Workflow", Options: []string{"wrong"}}},
	})
	if cmd != nil || form.projectFieldsSeen["FIRST"] {
		t.Fatal("old project field schema escaped its request session")
	}
}

func TestOldFormCompletionCannotChangeRootNavigation(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	form := newFormModel(nil, nil)
	_ = form.setupForm("FIRST")
	previous := form.generation
	_ = form.setupForm("SECOND")
	root := AppModel{state: stateForm, stateData: "SECOND", form: form}
	next, cmd := root.Update(cloneSubmittedMsg{
		generation: previous,
		issueID:    "FIRST-9", projectCodeToInvalidate: "FIRST",
	})
	if cmd != nil || next.(AppModel).state != stateForm {
		t.Fatal("stale clone completion changed the current screen")
	}
	next, cmd = next.Update(formContinueToIssueMsg{
		generation: previous, issueID: "FIRST-9",
	})
	if cmd != nil || next.(AppModel).state != stateForm {
		t.Fatal("stale form continuation opened the wrong issue")
	}
}

func TestOldIssueActionCannotReplaceAnotherProjectView(t *testing.T) {
	issues := newIssuesModel(nil, nil)
	_ = issues.initProject("FIRST", false)
	staleGeneration := issues.generation
	_ = issues.initProject("SECOND", false)
	issues.loading = false
	issues.issues = []ytcli.Issue{{IDReadable: "SECOND-2", Summary: "Current"}}
	next, cmd := issues.Update(actionFinishedMsg{generation: staleGeneration})
	if cmd != nil || next.loading || len(next.issues) != 1 || next.issues[0].IDReadable != "SECOND-2" {
		t.Fatal("old action completion refreshed a different project's list")
	}
}

func TestOldDashboardActionCannotReplaceNewerSession(t *testing.T) {
	dashboard := newDashboardModel(nil, nil)
	dashboard.generation = 42
	dashboard.issues = []ytcli.Issue{{IDReadable: "SECOND-2"}}
	dashboard.loadingIssues = false
	next, cmd := dashboard.Update(dashboardActionFinishedMsg{generation: 41})
	if cmd != nil || next.loadingIssues || len(next.issues) != 1 {
		t.Fatal("stale dashboard action restarted data loading")
	}
}
