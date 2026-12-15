package ui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/joshan-kana/vela/apps/tui/config"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

func populatedDetailApp(width, height int) AppModel {
	cfg := &config.Config{RenderMarkdown: true}
	client := ytcli.NewClient()
	app := AppModel{state: stateDetail, width: width, height: height, cfg: cfg}
	app.detail = newDetailModel(client, cfg)
	app.detail.width, app.detail.height = width-4, height-3
	app.detail.loading = false
	app.detail.issue = &ytcli.Issue{
		IDReadable: "DEMO-1", Summary: "Fix unreliable issue actions after a network timeout",
		Description: "# Summary\n\nThe first action timed out before receiving an acknowledgement.\n\nThe original draft must survive.\n",
		Project:     &ytcli.Project{ID: "p", ShortName: "DEMO", Name: "Product Infrastructure"},
		CustomFields: []ytcli.CustomField{
			{Name: "Workflow", Type: "StateIssueCustomField", Value: map[string]interface{}{"name": "In Progress"}},
			{Name: "Assignee", Type: "SingleUserIssueCustomField", Value: map[string]interface{}{"fullName": "Morgan Lee", "login": "morgan"}},
			{Name: "Priority", Type: "SingleEnumIssueCustomField", Value: map[string]interface{}{"name": "High"}},
			{Name: "Type", Type: "SingleEnumIssueCustomField", Value: map[string]interface{}{"name": "Bug"}},
			{Name: "Sprint", Type: "SingleEnumIssueCustomField", Value: map[string]interface{}{"name": "Sprint 42"}},
			{Name: "Component", Type: "SingleEnumIssueCustomField", Value: map[string]interface{}{"name": "Terminal"}},
		},
		Parent:   &ytcli.IssueLink{Issues: []ytcli.Issue{{IDReadable: "DEMO-20", Summary: "Reliable writes"}}},
		Subtasks: &ytcli.IssueLink{Issues: []ytcli.Issue{{IDReadable: "DEMO-21", Summary: "Recovery"}}},
		Links: []ytcli.IssueLink{{
			ID: "link", Direction: "OUTWARD", LinkType: &ytcli.IssueLinkType{SourceToTarget: "depends on"},
			Issues: []ytcli.Issue{
				{IDReadable: "DEMO-2", Summary: "Write an operation checkpoint"},
				{IDReadable: "DEMO-3", Summary: "Show the user the exact action before recovering"},
			},
		}},
		Attachments: []ytcli.Attachment{{ID: "attachment", Name: "diagnostic.txt", Size: 500}},
		Reporter:    &ytcli.User{FullName: "Taylor Quinn"},
		Updated:     1765890000000,
	}
	app.detail.projectFields = []ytcli.ChoiceField{
		{Name: "Workflow", IssueType: "StateIssueCustomField", ValueType: "state[1]", Options: []string{"Open", "In Progress", "Done"}},
		{Name: "Assignee", IssueType: "SingleUserIssueCustomField", ValueType: "user[1]", Options: []string{"morgan", "taylor"}},
		{Name: "Priority", IssueType: "SingleEnumIssueCustomField", ValueType: "enum[1]", Options: []string{"High", "Normal"}},
	}
	app.detail.updateViewportSizes()
	app.detail.updateViewportContents()
	return app
}

func visibleDetailCoordinate(t *testing.T, app AppModel, text string) (int, int) {
	t.Helper()
	for y, line := range strings.Split(stripAnsi(app.View()), "\n") {
		if at := strings.Index(line, text); at >= 0 {
			return ansi.StringWidth(line[:at]) + 1, y
		}
	}
	t.Fatalf("did not render %q in %dx%d", text, app.width, app.height)
	return 0, 0
}

func TestWideDetailEditorsKeepDraftAndCursorVisibleAboveLongProperties(t *testing.T) {
	for _, size := range [][2]int{{100, 30}, {120, 36}, {160, 42}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			app := populatedDetailApp(size[0], size[1])
			app.detail.mode = modeCommentInput
			app.detail.commentInput.SetValue("A draft the user must be able to read while editing")
			app.detail.updateViewportSizes()
			display := stripAnsi(app.View())
			if !strings.Contains(display, "A draft the user must be able to read while editing") {
				t.Fatal("active composer disappeared behind long properties rail")
			}
			if !strings.Contains(display, "Submit") {
				t.Fatal("comment composer controls are not visible")
			}
			if len(strings.Split(display, "\n")) > size[1] {
				t.Fatal("comment editor overflowed terminal height")
			}
			for _, line := range strings.Split(display, "\n") {
				if ansi.StringWidth(line) > size[0] {
					t.Fatal("comment editor overflowed terminal width")
				}
			}
		})
	}
}

func TestCompactDetailPreservesDescriptionReadingSpace(t *testing.T) {
	app := populatedDetailApp(45, 16)
	view := stripAnsi(app.View())
	if !strings.Contains(view, "The first action") {
		t.Fatalf("compact issue header displaced the description: %q", view)
	}
	if !strings.Contains(view, "In Progress") {
		t.Fatal("compact header lost the essential issue state")
	}
}

func TestPointerEditsTheVisiblePropertyAndIgnoresReadOnlyFields(t *testing.T) {
	for _, size := range [][2]int{{120, 36}, {160, 42}} {
		app := populatedDetailApp(size[0], size[1])
		x, y := visibleDetailCoordinate(t, app, "High")
		next, cmd := app.handleMouse(leftClick(x, y))
		app = next.(AppModel)
		if cmd != nil || app.detail.mode != modeFieldValue || app.detail.editField.Name != "Priority" {
			t.Fatalf("%dx%d Priority click edited %s in mode %v", size[0], size[1], app.detail.editField.Name, app.detail.mode)
		}
		app.detail.mode = modeNormal
		x, y = visibleDetailCoordinate(t, app, "Taylor Quinn")
		next, cmd = app.handleMouse(leftClick(x, y))
		app = next.(AppModel)
		if cmd != nil || app.detail.mode != modeNormal {
			t.Fatal("read-only Reporter activated an editor")
		}
		x, y = visibleDetailCoordinate(t, app, "Edit project fields")
		next, cmd = app.handleMouse(leftClick(x, y))
		app = next.(AppModel)
		if cmd != nil || app.detail.mode != modeFieldList {
			t.Fatal("visible edit-fields action is not pointer-accessible")
		}
	}
}

func TestPointerRelationsSelectThenActivateTheSameIssueAsEnter(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {120, 36}} {
		app := populatedDetailApp(size[0], size[1])
		app.detail.activeViewport = 2
		app.detail.updateViewportContents()
		x, y := visibleDetailCoordinate(t, app, "DEMO-3")
		next, cmd := app.handleMouse(leftClick(x, y))
		app = next.(AppModel)
		if cmd != nil || app.detail.linksCursor != 1 {
			t.Fatalf("%dx%d first click failed to select DEMO-3", size[0], size[1])
		}
		_, cmd = app.handleMouse(leftClick(x, y))
		if cmd == nil {
			t.Fatalf("%dx%d second click did not navigate", size[0], size[1])
		}
		route, ok := cmd().(pushStateMsg)
		if !ok || route.state != stateDetail || route.data != "DEMO-3" {
			t.Fatalf("%dx%d pointer opened wrong relation: %#v", size[0], size[1], route)
		}
		app.detail.openFieldInspector()
		before := app.detail.linksCursor
		next, _ = app.handleMouse(leftClick(x, y))
		if next.(AppModel).detail.linksCursor != before {
			t.Fatal("pointer click leaked through field inspector")
		}
	}
}

func TestParentAndSubtasksAreNavigableRelations(t *testing.T) {
	app := populatedDetailApp(120, 36)
	app.detail.activeViewport = 2
	app.detail.updateViewportContents()
	seen := map[string]int{}
	for _, item := range app.detail.linkedIssues {
		seen[item.idReadable]++
	}
	for _, id := range []string{"DEMO-2", "DEMO-3", "DEMO-20", "DEMO-21"} {
		if seen[id] != 1 {
			t.Fatalf("%s appears %d times in Relations", id, seen[id])
		}
	}
	x, y := visibleDetailCoordinate(t, app, "DEMO-21")
	next, _ := app.handleMouse(leftClick(x, y))
	app = next.(AppModel)
	_, cmd := app.handleMouse(leftClick(x, y))
	if cmd == nil {
		t.Fatal("Subtask row could not be opened")
	}
	route, ok := cmd().(pushStateMsg)
	if !ok || route.data != "DEMO-21" {
		t.Fatalf("Subtask click opened wrong issue: %#v", route)
	}
}

func TestPointerAttachmentActivationSharesKeyboardBehavior(t *testing.T) {
	app := populatedDetailApp(120, 36)
	app.detail.activeViewport = 3
	app.detail.updateViewportContents()
	x, y := visibleDetailCoordinate(t, app, "diagnostic.txt")
	next, cmd := app.handleMouse(leftClick(x, y))
	app = next.(AppModel)
	if cmd == nil || !app.detail.loading {
		t.Fatal("clicking selected attachment did not start existing open operation")
	}
	// Returned command intentionally left unexecuted.
}

func TestPropertyValuesRenderHumanFriendlyAssigneeName(t *testing.T) {
	app := populatedDetailApp(120, 36)
	view := stripAnsi(app.View())
	if !strings.Contains(view, "Morgan Lee") || strings.Contains(view, "\"fullName\"") {
		t.Fatal("properties rail leaked raw user JSON")
	}
	app.detail.openFieldInspector()
	view = stripAnsi(app.View())
	if !strings.Contains(view, "Morgan Lee") || strings.Contains(view, "\"fullName\"") {
		t.Fatal("field inspector leaked raw user JSON")
	}
}

func TestWideDetailActionDialogsRemainVisibleWithLongProperties(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {100, 30}, {120, 36}, {160, 42}} {
		for _, mode := range []detailMode{modeAssignInput, modeStateSelect, modeDeleteAttachmentConfirm} {
			app := populatedDetailApp(size[0], size[1])
			app.detail.mode = mode
			app.detail.stateOptions = []string{"Open", "In Progress", "Done"}
			app.detail.assignFiltered = []ytcli.User{{Login: "morgan", FullName: "Morgan Lee"}}
			app.detail.updateViewportSizes()
			view := stripAnsi(app.View())
			want := map[detailMode]string{
				modeAssignInput:             "Assign Issue",
				modeStateSelect:             "Change status",
				modeDeleteAttachmentConfirm: "Delete Attachment",
			}[mode]
			if mode == modeStateSelect && size[0] >= 104 && size[1] >= 33 {
				want = "Select State"
			}
			if !strings.Contains(view, want) {
				t.Errorf("%dx%d mode %d: active action %q is invisible", size[0], size[1], mode, want)
			}
			if len(strings.Split(view, "\n")) > size[1] {
				t.Errorf("%dx%d mode %d: dialog is too tall", size[0], size[1], mode)
			}
			for _, line := range strings.Split(view, "\n") {
				if ansi.StringWidth(line) > size[0] {
					t.Errorf("%dx%d mode %d: dialog is too wide", size[0], size[1], mode)
					break
				}
			}
		}
	}
}
