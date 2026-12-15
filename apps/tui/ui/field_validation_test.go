package ui

import (
	"github.com/joshan-kana/vela/apps/tui/ytcli"
	"strings"
	"testing"
)

func TestProjectRequiredDefaultsAreSelectedOnCreate(t *testing.T) {
	m := newFormModel(nil, nil)
	m.initialProjectCode = "SAMPLE"
	m.projectChoices = map[string][]ytcli.ChoiceField{
		"SAMPLE": {
			{Name: "Status", IssueType: "StateIssueCustomField", ValueType: "state[1]", Required: true, Options: []string{"Queued", "Approved"}, DefaultValues: []string{"Queued"}},
			{Name: "Priority", IssueType: "SingleEnumIssueCustomField", ValueType: "enum[1]", Required: true, Options: []string{"Normal", "High"}, DefaultValues: []string{"Normal"}},
		},
	}
	m.prepareChoiceFields(nil)
	result, err := m.validatedChoiceFields()
	if err != nil || len(result) != 2 {
		t.Fatalf("required project defaults not used: %v, %+v", err, result)
	}
	for _, field := range result {
		if len(field.Values) != 1 {
			t.Fatalf("field %s missing default", field.Name)
		}
	}
}

func TestRequiredProjectFieldsWithoutDefaultsCannotSubmit(t *testing.T) {
	m := newFormModel(nil, nil)
	m.initialProjectCode = "SAMPLE"
	m.projectChoices = map[string][]ytcli.ChoiceField{"SAMPLE": {
		{Name: "Impact", IssueType: "SingleEnumIssueCustomField", ValueType: "enum[1]", Required: true, Options: []string{"Low", "High"}},
	}}
	m.prepareChoiceFields(nil)
	if _, err := m.validatedChoiceFields(); err == nil || !strings.Contains(err.Error(), "Impact") {
		t.Fatalf("invalid form was accepted: %v", err)
	}
	m.choiceSelected["Impact"]["High"] = true
	if _, err := m.validatedChoiceFields(); err != nil {
		t.Fatal(err)
	}
}

func TestInvalidScalarValueNeverDroppedSilently(t *testing.T) {
	m := newFormModel(nil, nil)
	m.initialProjectCode = "SAMPLE"
	m.projectChoices = map[string][]ytcli.ChoiceField{"SAMPLE": {
		{Name: "Budget", IssueType: "SimpleIssueCustomField", ValueType: "float"},
	}}
	m.prepareChoiceFields(nil)
	m.scalarSelected["Budget"] = "NaN"
	if _, err := m.validatedChoiceFields(); err == nil {
		t.Fatal("invalid number silently discarded")
	}
}
