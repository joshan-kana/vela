package ui

import (
	"fmt"
	"testing"

	"github.com/joshan-kana/vela/apps/tui/config"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

func TestPointerHitsExactlyTheDisplayedFieldAndChoice(t *testing.T) {
	for _, size := range []struct{ width, height int }{{45, 16}, {80, 24}, {120, 35}} {
		t.Run(fmt.Sprintf("%dx%d", size.width, size.height), func(t *testing.T) {
			cfg := &config.Config{}
			m := AppModel{state: stateDetail, width: size.width, height: size.height, cfg: cfg, detail: newDetailModel(nil, cfg)}
			m.detail.width, m.detail.height = size.width-4, size.height-3
			m.detail.issue = &ytcli.Issue{IDReadable: "EX-1"}
			m.detail.loading = false
			m.detail.projectFields = []ytcli.ChoiceField{
				{Name: "Priority", ValueType: "enum", Options: []string{"High", "Low"}},
				{Name: "Sprint", ValueType: "enum", Options: []string{"Current", "Next"}},
			}
			m.detail.openFieldInspector()
			popup := m.detail.renderFieldInspector()
			x, y := modalClickPosition(m.detail.width, m.detail.height, popup, renderedModalLabelRow(t, popup, "▸ Priority"))
			x += 2
			next, _ := m.handleMouse(leftClick(x, y))
			m = next.(AppModel)
			if m.detail.mode != modeFieldValue || m.detail.editField.Name != "Priority" {
				t.Fatalf("click on highlighted Priority row chose %q (mode %v)", m.detail.editField.Name, m.detail.mode)
			}
			popup = m.detail.renderFieldInspector()
			x, y = modalClickPosition(m.detail.width, m.detail.height, popup, renderedModalLabelRow(t, popup, "Low"))
			next, _ = m.handleMouse(leftClick(x+2, y))
			m = next.(AppModel)
			if m.detail.fieldValueCursor != 1 {
				t.Fatalf("click on second choice selected index %d", m.detail.fieldValueCursor)
			}
		})
	}
}

func TestFieldPointerCannotQueueOverlappingWrites(t *testing.T) {
	cfg := &config.Config{}
	m := AppModel{state: stateDetail, width: 80, height: 24, cfg: cfg, detail: newDetailModel(nil, cfg)}
	m.detail.width, m.detail.height = 76, 21
	m.detail.issue = &ytcli.Issue{IDReadable: "EX-1"}
	m.detail.projectFields = []ytcli.ChoiceField{{Name: "Priority", ValueType: "enum", Options: []string{"High", "Low"}}}
	m.detail.openFieldInspector()
	m.detail.chooseProjectField(m.detail.projectFields[0])
	popup := m.detail.renderFieldInspector()
	x, y := modalClickPosition(m.detail.width, m.detail.height, popup, renderedModalLabelRow(t, popup, "High"))
	m.detail.loading = true
	next, cmd := m.handleMouse(leftClick(x+2, y))
	if cmd != nil || next.(AppModel).detail.fieldValueCursor != m.detail.fieldValueCursor {
		t.Fatal("field pointer accepted a selection during an in-flight write")
	}
	if cmd := m.detail.submitFieldValue(ytcli.SelectedField{Name: "Priority"}); cmd != nil {
		t.Fatal("write coordinator queued a duplicate field update")
	}
}

func TestScrolledFieldPopupHitTargetsMatchVisibleRows(t *testing.T) {
	cfg := &config.Config{}
	m := AppModel{state: stateDetail, width: 45, height: 16, cfg: cfg, detail: newDetailModel(nil, cfg)}
	m.detail.width, m.detail.height = 41, 13
	m.detail.issue = &ytcli.Issue{IDReadable: "EX-1"}
	m.detail.loading = false
	for i := 0; i < 20; i++ {
		m.detail.projectFields = append(m.detail.projectFields, ytcli.ChoiceField{Name: fmt.Sprintf("Field %02d", i), ValueType: "enum", Options: []string{"First", "Second"}})
	}
	m.detail.openFieldInspector()
	m.detail.fieldCursor = 15
	popup := m.detail.renderFieldInspector()
	x, y := modalClickPosition(m.detail.width, m.detail.height, popup, renderedModalLabelRow(t, popup, "Field 13"))
	next, _ := m.handleMouse(leftClick(x+2, y))
	if next.(AppModel).detail.fieldCursor != 13 {
		t.Fatalf("clicked row 13 but selected %d", next.(AppModel).detail.fieldCursor)
	}
}
