package ui

import (
	"github.com/joshan-kana/vela/apps/tui/ytcli"
	"strings"
	"testing"
)

func TestConditionalRequiredFieldsAppearAndValidateOnlyWhenApplicable(t *testing.T) {
	parent := ytcli.ChoiceField{
		Name: "Category", IssueType: "SingleEnumIssueCustomField", ValueType: "enum[1]",
		Options: []string{"Bug", "Feature"}, Required: true, DefaultValues: []string{"Feature"},
	}
	child := ytcli.ChoiceField{
		Name: "Severity", IssueType: "SingleEnumIssueCustomField", ValueType: "enum[1]",
		Options: []string{"Critical"}, Required: true,
		Condition: &ytcli.FieldCondition{Controller: "Category", AllowedValues: []string{"Bug"}},
	}
	m := newFormModel(nil, nil)
	m.initialProjectCode = "EX"
	m.projectChoices = map[string][]ytcli.ChoiceField{"EX": {parent, child}}
	m.projectFieldsSeen = map[string]bool{"EX": true}
	m.prepareChoiceFields(nil)
	if fields := m.applicableChoiceFields(); len(fields) != 1 {
		t.Fatalf("hidden field shown for default selection: %+v", fields)
	}
	if _, err := m.validatedChoiceFields(); err != nil {
		t.Fatalf("hidden required field blocked form: %v", err)
	}
	m.choiceSelected["Category"] = map[string]bool{"Bug": true}
	if fields := m.applicableChoiceFields(); len(fields) != 2 {
		t.Fatalf("condition didn't update: %+v", fields)
	}
	if _, err := m.validatedChoiceFields(); err == nil || !strings.Contains(err.Error(), "Severity") {
		t.Fatalf("visible required field did not validate: %v", err)
	}
	m.choiceSelected["Severity"] = map[string]bool{"Critical": true}
	changed, err := m.validatedChoiceFields()
	if err != nil || len(changed) != 2 {
		t.Fatalf("valid conditional form was rejected: %+v, err=%v", changed, err)
	}
	m.choiceSelected["Category"] = map[string]bool{"Feature": true}
	changed, err = m.validatedChoiceFields()
	if err != nil || len(changed) != 1 {
		t.Fatalf("hidden field was erroneously sent: %+v, err=%v", changed, err)
	}
}

func TestUnknownRequiredFieldCannotSilentlyDisappear(t *testing.T) {
	m := newFormModel(nil, nil)
	m.initialProjectCode = "EX"
	m.projectChoices = map[string][]ytcli.ChoiceField{"EX": {
		{Name: "VendorField", ValueType: "vendor-custom", Unsupported: true, Required: true},
	}}
	m.prepareChoiceFields(nil)
	if _, err := m.validatedChoiceFields(); err == nil || !strings.Contains(err.Error(), "VendorField") {
		t.Fatalf("unimplemented required field was silently ignored: %v", err)
	}
}
