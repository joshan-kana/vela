package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/joshan-kana/vela/apps/tui/config"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

func TestCalendarDateRemainsStableAcrossLocalTimezones(t *testing.T) {
	original := time.Local
	defer func() { time.Local = original }()
	for _, hours := range []int{-12, 0, 8, 14} {
		t.Run(time.FixedZone("zone", hours*3600).String(), func(t *testing.T) {
			time.Local = time.FixedZone("zone", hours*3600)
			day := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC).UnixMilli()
			dateField := ytcli.ChoiceField{Name: "Start Date", ValueType: "date", IssueType: "DateIssueCustomField", Date: true}
			m := newDetailModel(nil, nil)
			m.issue = &ytcli.Issue{IDReadable: "EX-1", CustomFields: []ytcli.CustomField{{Name: "Start Date", Type: "DateIssueCustomField", Value: float64(day)}}}
			m.chooseProjectField(dateField)
			if got := m.fieldValueFilter.Value(); got != "2026-12-14" {
				t.Fatalf("editor shifted calendar day: %s", got)
			}

			form := newFormModel(nil, &config.Config{})
			form.projects = []ytcli.Project{{ShortName: "EX"}}
			form.projectFieldsSeen = map[string]bool{"EX": true}
			form.projectChoices = map[string][]ytcli.ChoiceField{"EX": {dateField}}
			form.choiceFieldIndex = 0
			form.dateSelected = map[string]*int64{"Start Date": &day}
			form.openChoicePicker()
			if form.dateCursor.Format("2006-01-02") != "2026-12-14" {
				t.Fatalf("calendar selected wrong day: %v", form.dateCursor)
			}
			if display := stripAnsi(form.renderChoiceFields(50)); !strings.Contains(display, "Start Date: 2026-12-14") {
				t.Fatalf("form summary shifted date: %s", display)
			}
			if picker := stripAnsi(form.renderDatePicker(dateField)); !strings.Contains(picker, "December 2026") && !strings.Contains(picker, "Dec 2026") {
				t.Fatalf("calendar rendered wrong month: %s", picker)
			}
		})
	}
}
