package ui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

type formHitbox struct {
	field       formField
	choiceIndex int
	row         int
	height      int
	side        bool
	x0, x1      int
	y0          int
	clipTop     int
	clipBottom  int
}

type formViewportState struct {
	mainOffset, mainMax    int
	sideOffset, sideMax    int
	sideHeader, sideHeight int
}

func (m formModel) pointerField(x, y int) (formField, int, bool) {
	if m.loading || x < 0 || x >= m.width || y < 0 {
		return 0, 0, false
	}
	_, hits, _ := m.renderForm()
	for _, hit := range hits {
		if x >= hit.x0 && x < hit.x1 &&
			y >= hit.y0 && y < hit.y0+hit.height &&
			y >= hit.clipTop && y < hit.clipBottom {
			return hit.field, hit.choiceIndex, true
		}
	}
	return 0, 0, false
}

func (m *formModel) scrollAt(x, y, direction int) {
	if m.loading || m.errPopupShow || m.confirmRetry || m.discardPrompt {
		return
	}
	if field, _, ok := m.pointerField(x, y); ok && field == fieldDescription {
		// The Description editor has its own viewport. Forward wheel
		// events there rather than moving the outer form or its focus.
		button := tea.MouseButtonWheelDown
		if direction < 0 {
			button = tea.MouseButtonWheelUp
		}
		wasFocused := m.focusIndex == fieldDescription
		if !wasFocused {
			m.descTextArea.Focus()
		}
		next, _ := m.descTextArea.Update(tea.MouseMsg{Button: button, Action: tea.MouseActionPress})
		m.descTextArea = next
		if !wasFocused {
			m.descTextArea.Blur()
		}
		return
	}
	_, _, state := m.renderForm()
	wide := m.wideFormLayout()
	sideStart := m.formTargetWidth() + 4
	if wide && x >= sideStart {
		m.sideScrollManual = true
		m.sideScroll = max(0, min(state.sideMax, state.sideOffset+direction))
		return
	}
	m.formScrollManual = true
	m.formScroll = max(0, min(state.mainMax, state.mainOffset+direction))
}

func (m AppModel) clickForm(x, y int) (tea.Model, tea.Cmd) {
	if m.form.loading || m.form.filepickerActive || m.form.choiceOpen ||
		m.form.projectPickerOpen || m.form.dateOpen || m.form.errPopupShow ||
		m.form.discardPrompt || m.form.confirmRetry {
		return m, nil
	}
	// The shared footer owns its controls; these invoke the same operations
	// used by the keyboard, including save validation and draft protection.
	if y == m.height-3 {
		lines := strings.Split(stripAnsi(m.View()), "\n")
		if y < 0 || y >= len(lines) {
			return m, nil
		}
		line := lines[y]
		hit := func(label string) bool {
			at := strings.Index(line, label)
			if at < 0 {
				return false
			}
			start := ansi.StringWidth(line[:at])
			return x >= start && x < start+ansi.StringWidth(label)
		}
		if hit(configuredActionHint(m.cfg, "form.submit") + " Save") {
			next, cmd := m.form.submitForm()
			m.form = next
			return m, cmd
		}
		if hit("Esc Back") {
			next, cmd := m.form.Update(tea.KeyMsg{Type: tea.KeyEsc})
			m.form = next
			return m, cmd
		}
		if help := m.modifiedHelpHint(); help != "" && hit(help+" Help") {
			m.openHelp()
		}
		return m, nil
	}
	field, choiceIndex, ok := m.form.pointerField(x-2, y)
	if !ok {
		return m, nil
	}
	if m.form.focusIndex == field {
		if field == fieldProject || field == fieldChoices {
			if field != fieldChoices || m.form.choiceFieldIndex == choiceIndex {
				next, cmd := m.form.Update(tea.KeyMsg{Type: tea.KeyEnter})
				m.form = next
				return m, cmd
			}
		}
	} else {
		m.form.blurCurrent()
		m.form.focusIndex = field
		m.form.focusCurrent()
	}
	if field == fieldChoices {
		m.form.choiceFieldIndex = choiceIndex
	}
	m.form.formScrollManual, m.form.sideScrollManual = false, false
	return m, nil
}
