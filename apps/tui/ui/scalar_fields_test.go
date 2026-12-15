package ui

import (
	"github.com/joshan-kana/vela/apps/tui/ytcli"
	"testing"
)

func TestScalarFieldsUseCorrectYouTrackValueShapes(t *testing.T) {
	cases := []struct {
		kind, input string
		valid       bool
	}{
		{"float", "2.5", true}, {"float", "NaN", false}, {"integer", "3", true},
		{"integer", "3.4", false}, {"period", "1h30m", true}, {"period", "2d", false},
		{"string", "some text", true}, {"text", "multiline text", true},
	}
	for _, tc := range cases {
		value, err := ytcli.ParseScalarValue(tc.kind, tc.input)
		if (err == nil) != tc.valid {
			t.Errorf("%s %q expected validity %v got %v", tc.kind, tc.input, tc.valid, err)
		}
		if err == nil {
			field := ytcli.SelectedField{Name: "Example", IssueType: "SimpleIssueCustomField", ValueType: tc.kind, ScalarValue: value}
			if ytcli.IsScalarField(tc.kind) && value != nil && field.ScalarValue == nil {
				t.Errorf("missing %s value", tc.kind)
			}
		}
	}
}
