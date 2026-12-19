package ui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/config"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

func TestPickerRuntimeBindingsDriveFormProjectSelectionAndHelp(t *testing.T) {
	cfg := &config.Config{Keybindings: map[string][]string{
		"picker.open": {"ctrl+e"}, "picker.cancel": {"ctrl+t"}, "picker.next": {"ctrl+x"},
	}}
	if err := validateActionBindings(cfg.Keybindings); err != nil {
		t.Fatal(err)
	}
	m := newFormModel(nil, cfg)
	m.width, m.height = 80, 24
	m.projects = []ytcli.Project{{ShortName: "AA", Name: "First"}, {ShortName: "BB", Name: "Second"}}
	m.openProjectPicker()
	if got := stripAnsi(m.renderProjectPicker()); !strings.Contains(got, "Ctrl+E Select") || !strings.Contains(got, "Ctrl+T Close") {
		t.Fatalf("remapped project hints missing: %q", got)
	}
	m.updateProjectPicker(tea.KeyMsg{Type: tea.KeyDown})
	if m.projectPickerCursor != 0 {
		t.Fatal("released Down still navigated picker")
	}
	m.updateProjectPicker(tea.KeyMsg{Type: tea.KeyCtrlX})
	if m.projectPickerCursor != 1 {
		t.Fatal("new Next key did not navigate picker")
	}
	m.updateProjectPicker(tea.KeyMsg{Type: tea.KeyEnter})
	if !m.projectPickerOpen {
		t.Fatal("released Enter still opened project")
	}
	m.updateProjectPicker(tea.KeyMsg{Type: tea.KeyCtrlE})
	if m.projectPickerOpen || m.projectIndex != 1 {
		t.Fatalf("new Open key did not select second project, index=%d", m.projectIndex)
	}
}

func TestRemappedPickerControlsAlsoDriveSchemaFiltering(t *testing.T) {
	cfg := &config.Config{Keybindings: map[string][]string{"picker.open": {"ctrl+e"}, "picker.next": {"ctrl+x"}, "picker.cancel": {"ctrl+t"}, "picker.toggle": {"ctrl+f"}}}
	if err := validateActionBindings(cfg.Keybindings); err != nil {
		t.Fatal(err)
	}
	m := newIssuesModel(nil, cfg)
	m.schemaFilterOpen = true
	m.schemaFilterStage = "fields"
	m.schemaFilterInput = textinput.New()
	m.schemaFilterInput.Focus()
	m.schemaFilterFields = []ytcli.ChoiceField{{Name: "Priority", Options: []string{"High", "Low"}}, {Name: "Sprint", Options: []string{"Current"}}}
	m.schemaFilterCursor = 0
	m.updateSchemaFilter(tea.KeyMsg{Type: tea.KeyDown})
	if m.schemaFilterCursor != 0 {
		t.Fatal("released Down still selected next field")
	}
	m.updateSchemaFilter(tea.KeyMsg{Type: tea.KeyCtrlX})
	if m.schemaFilterCursor != 1 {
		t.Fatal("new Next key did not select second field")
	}
	m.updateSchemaFilter(tea.KeyMsg{Type: tea.KeyEnter})
	if m.schemaFilterStage != "fields" {
		t.Fatal("released Enter still opened a schema field")
	}
	m.updateSchemaFilter(tea.KeyMsg{Type: tea.KeyCtrlE})
	if m.schemaFilterStage != "values" || m.schemaFilterField.Name != "Sprint" {
		t.Fatal("new Open key did not enter selected schema field")
	}
	m.updateSchemaFilter(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("?")})
	if m.schemaFilterInput.Value() != "?" {
		t.Fatal("typed question mark was swallowed")
	}
	m.schemaFilterInput.SetValue("")
	m.updateSchemaFilter(tea.KeyMsg{Type: tea.KeyCtrlF})
	if !m.schemaFilterChosen["Current"] {
		t.Fatal("configured toggle did not select schema value")
	}
	if got := stripAnsi(m.renderSchemaFilter()); !strings.Contains(got, "Ctrl+F Toggle") || !strings.Contains(got, "Ctrl+E Apply") {
		t.Fatalf("schema hint is stale: %q", got)
	}
}

func TestCalendarRuntimeBindingsReplaceFormerKeys(t *testing.T) {
	cfg := &config.Config{Keybindings: map[string][]string{"calendar.nextDay": {"ctrl+x"}, "calendar.select": {"ctrl+e"}, "calendar.cancel": {"ctrl+t"}}}
	if err := validateActionBindings(cfg.Keybindings); err != nil {
		t.Fatal(err)
	}
	m := newFormModel(nil, cfg)
	m.projects = []ytcli.Project{{ShortName: "AA"}}
	m.projectChoices = map[string][]ytcli.ChoiceField{"AA": {{Name: "Due", ValueType: "date", Date: true}}}
	m.projectFieldsSeen = map[string]bool{"AA": true}
	m.dateSelected = map[string]*int64{}
	m.dateCursor = time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	m.dateOpen = true
	m.updateDatePicker(tea.KeyMsg{Type: tea.KeyRight})
	if m.dateCursor.Day() != 14 {
		t.Fatal("released Right still changes date")
	}
	m.updateDatePicker(tea.KeyMsg{Type: tea.KeyCtrlX})
	if m.dateCursor.Day() != 15 {
		t.Fatal("new calendar next day binding did not work")
	}
	m.updateDatePicker(tea.KeyMsg{Type: tea.KeyEnter})
	if !m.dateOpen {
		t.Fatal("released Enter still submitted date")
	}
	m.updateDatePicker(tea.KeyMsg{Type: tea.KeyCtrlE})
	if m.dateOpen || m.dateSelected["Due"] == nil {
		t.Fatal("new date select key failed")
	}
	if got := stripAnsi(m.renderDatePicker(m.projectChoices["AA"][0])); !strings.Contains(got, "Ctrl+E Set") || !strings.Contains(got, "Ctrl+T Back") {
		t.Fatalf("calendar help is stale: %q", got)
	}
}

func TestPickerCommandPaletteUsesRemappedActions(t *testing.T) {
	m := NewAppModel("")
	m.state = stateDashboard
	m.cfg.Keybindings = map[string][]string{"picker.next": {"ctrl+x"}, "picker.cancel": {"ctrl+t"}, "picker.open": {"ctrl+e"}}
	if err := validateActionBindings(m.cfg.Keybindings); err != nil {
		t.Fatal(err)
	}
	_ = m.openPalette(paletteCommands)
	m.updatePalette(tea.KeyMsg{Type: tea.KeyDown})
	if m.paletteCursor != 0 {
		t.Fatal("released palette Down still worked")
	}
	m.updatePalette(tea.KeyMsg{Type: tea.KeyCtrlX})
	if m.paletteCursor != 1 {
		t.Fatal("configured palette Next not accepted")
	}
	m.updatePalette(tea.KeyMsg{Type: tea.KeyEsc})
	if !m.paletteShow {
		t.Fatal("released Esc dismissed palette")
	}
	if got := stripAnsi(m.renderPalette()); !strings.Contains(got, "Ctrl+E Open") || !strings.Contains(got, "Ctrl+T Back") {
		t.Fatalf("palette advertises released actions: %q", got)
	}
	m.updatePalette(tea.KeyMsg{Type: tea.KeyCtrlT})
	if m.paletteShow {
		t.Fatal("configured Cancel did not dismiss palette")
	}
}

func TestPointerActivatesRemappedPickerWithoutSyntheticEnter(t *testing.T) {
	for _, size := range []struct{ w, h int }{{45, 16}, {80, 24}, {120, 35}} {
		t.Run(fmt.Sprintf("%dx%d", size.w, size.h), func(t *testing.T) {
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
			cfg := &config.Config{Keybindings: map[string][]string{"picker.open": {"ctrl+e"}}}
			app := AppModel{state: stateForm, width: size.w, height: size.h, cfg: cfg, form: newFormModel(nil, cfg)}
			app.form.width, app.form.height = size.w-4, size.h-3
			app.form.projects = []ytcli.Project{{ShortName: "AA", Name: "First"}, {ShortName: "BB", Name: "Second"}}
			app.form.openProjectPicker()
			popup := app.form.renderProjectPicker()
			x, y := modalClickPosition(size.w, size.h, popup, renderedModalLabelRow(t, popup, "▸ AA"))
			next, _ := app.handleMouse(leftClick(x, y))
			result := next.(AppModel)
			if result.form.projectPickerOpen {
				t.Fatalf("click on selected project did not activate with remapped Enter: cursor %d, click (%d,%d), popup=%q", result.form.projectPickerCursor, x, y, stripAnsi(popup))
			}

			app = AppModel{state: stateForm, width: size.w, height: size.h, cfg: cfg, form: newFormModel(nil, cfg)}
			app.form.width, app.form.height = size.w-4, size.h-3
			app.form.projects = []ytcli.Project{{ShortName: "AA", Name: "First"}}
			app.form.projectChoices = map[string][]ytcli.ChoiceField{"AA": {{Name: "Priority", ValueType: "enum[1]", Options: []string{"High", "Low"}}}}
			app.form.projectFieldsSeen = map[string]bool{"AA": true}
			app.form.choiceSelected = map[string]map[string]bool{"Priority": {}}
			app.form.focusIndex = fieldChoices
			app.form.choiceFieldIndex = 0
			app.form.openChoicePicker()
			popup = app.form.renderChoicePicker()
			x, y = modalClickPosition(size.w, size.h, popup, renderedModalLabelRow(t, popup, "High"))
			next, _ = app.handleMouse(leftClick(x, y))
			result = next.(AppModel)
			if result.form.choiceOpen || !result.form.choiceSelected["Priority"]["High"] {
				t.Fatalf("click did not choose current single-value option: %#v", result.form.choiceSelected)
			}
		})
	}
}
