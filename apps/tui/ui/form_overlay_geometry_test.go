package ui

import (
	"errors"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

func TestFormOverlaysFitCompactTerminals(t *testing.T) {
	for _, size := range [][2]int{{42, 14}, {55, 18}, {78, 25}, {120, 35}} {
		m := newFormModel(nil, nil)
		m.width, m.height = size[0]-4, size[1]-3
		m.setupForm("EX")
		m.loading = false
		m.projects = []ytcli.Project{{ShortName: "EX", Name: "Example"}}
		m.projectChoices = map[string][]ytcli.ChoiceField{"EX": {
			{Name: "Priority", ValueType: "enum[1]", IssueType: "SingleEnumIssueCustomField",
				Options: []string{"Urgent", "High", "Normal", "Low"}},
		}}
		m.projectFieldsSeen = map[string]bool{"EX": true}
		m.prepareChoiceFields(nil)
		cases := []struct {
			name  string
			setup func()
		}{
			{"error", func() {
				m.err = errors.New("The server rejected this request; keep the draft and retry")
				m.errPopupShow = true
			}},
			{"discard", func() { m.errPopupShow = false; m.discardPrompt = true }},
			{"choice", func() { m.discardPrompt = false; m.choiceOpen = true; m.focusIndex = fieldChoices }},
			{"project", func() { m.choiceOpen = false; m.projectPickerOpen = true }},
		}
		for _, tc := range cases {
			tc.setup()
			app := AppModel{state: stateForm, width: size[0], height: size[1], form: m}
			view := app.View()
			if width, height := lipgloss.Width(view), lipgloss.Height(view); width > size[0] || height > size[1] {
				t.Errorf("%dx%d %s popup overflows: %dx%d", size[0], size[1], tc.name, width, height)
			}
			if !strings.Contains(stripAnsi(view), "Esc") {
				t.Errorf("%dx%d %s popup lost its close affordance", size[0], size[1], tc.name)
			}
		}
	}
}
