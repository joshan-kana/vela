package ui

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestDescriptionWheelScrollsNestedEditorWithoutChangingFocusOrText(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {120, 36}} {
		for _, focused := range []formField{fieldDescription, fieldSummary} {
			t.Run(fmt.Sprintf("%dx%d-focus%d", size[0], size[1], focused), func(t *testing.T) {
				m := schemaBackedForm(t, size[0], size[1])
				var lines []string
				for i := 0; i < 55; i++ {
					lines = append(lines, fmt.Sprintf("Paragraph %02d: useful issue context", i))
				}
				m.form.descTextArea.SetValue(strings.Join(lines, "\n"))
				m.form.focusIndex = focused
				m.form.focusCurrent()
				heading := mouseYForLabel(m.form.View(), "Description")
				if heading < 0 {
					t.Fatal("Description is not visible")
				}
				before := stripAnsi(m.form.View())
				value := m.form.descTextArea.Value()
				caret := m.form.descTextArea.Line()
				for i := 0; i < 4; i++ {
					next, _ := m.handleMouse(tea.MouseMsg{X: 8, Y: heading + 2,
						Button: tea.MouseButtonWheelDown, Action: tea.MouseActionPress})
					m = next.(AppModel)
				}
				after := stripAnsi(m.form.View())
				if before == after {
					t.Fatalf("description did not scroll after wheel input; focus=%d", focused)
				}
				if m.form.descTextArea.Value() != value || m.form.descTextArea.Line() != caret ||
					m.form.focusIndex != focused {
					t.Fatal("scroll altered content, caret or form focus")
				}
			})
		}
	}
}
