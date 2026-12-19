package ui

import (
	"github.com/joshan-kana/vela/apps/tui/config"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
	"strings"
	"testing"
	"time"
)

func TestActiveFieldModalNeverAdvertisesParentActions(t *testing.T) {
	cfg := &config.Config{Keybindings: map[string][]string{"detail.field": {"z"}, "global.help": {"ctrl+y"}}}
	app := AppModel{state: stateDetail, width: 80, cfg: cfg, detail: newDetailModel(nil, cfg)}
	app.detail.width, app.detail.height = 76, 21
	app.detail.issue = &ytcli.Issue{IDReadable: "EX-42"}
	app.detail.loading = false
	app.detail.openFieldInspector()
	footer := stripAnsi(app.footerHelp())
	for _, dead := range []string{"i Fields", "z Fields", "c Comment", "l Link"} {
		if strings.Contains(footer, dead) {
			t.Fatalf("inactive issue shortcut in field modal: %q", footer)
		}
	}
	if !strings.Contains(footer, "Enter Edit") {
		t.Fatalf("active modal control absent: %q", footer)
	}
}

func TestFormPickerDoesNotAdvertiseUnavailableOrReleasedSaveKey(t *testing.T) {
	cfg := &config.Config{Keybindings: map[string][]string{"form.submit": {"ctrl+x"}, "global.help": {"ctrl+y"}}}
	app := AppModel{state: stateForm, width: 80, cfg: cfg, form: newFormModel(nil, cfg)}
	for _, mode := range []string{"project", "choice", "date", "file"} {
		app.form.projectPickerOpen = mode == "project"
		app.form.choiceOpen = mode == "choice"
		app.form.dateOpen = mode == "date"
		app.form.filepickerActive = mode == "file"
		footer := stripAnsi(app.footerHelp())
		if strings.Contains(footer, "Ctrl+S Save") || strings.Contains(footer, "Ctrl+X Save") {
			t.Errorf("%s picker advertises save despite modal ownership: %q", mode, footer)
		}
		if !strings.Contains(footer, "Esc") {
			t.Errorf("%s picker lacks close control: %q", mode, footer)
		}
	}
}

func TestPropertiesRailDisplaysSchemaDateAndConfiguredHint(t *testing.T) {
	cfg := &config.Config{Keybindings: map[string][]string{"detail.field": {"z"}}}
	model := newDetailModel(nil, cfg)
	model.issue = &ytcli.Issue{IDReadable: "OTHER-7", CustomFields: []ytcli.CustomField{{Name: "Deadline", Type: "DateIssueCustomField", Value: float64(time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC).UnixMilli())}}}
	model.projectFields = []ytcli.ChoiceField{{Name: "Deadline", ValueType: "date", Date: true}}
	rail := stripAnsi(model.propertiesRail(38, 36))
	if !strings.Contains(rail, "2026-12-30") || strings.Contains(rail, "1798588800000") {
		t.Fatalf("date not normalized: %q", rail)
	}
	if !strings.Contains(rail, "z  Edit project fields") || strings.Contains(rail, "i  Edit project fields") {
		t.Fatalf("old field key still shown: %q", rail)
	}
}
