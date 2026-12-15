package ui

import "testing"

func TestProjectFieldFiltersPreserveLiteralChoiceValues(t *testing.T) {
	tests := []struct {
		field   string
		choices []string
		want    string
	}{
		{"Release", []string{"rc,final"}, "Release: {rc,final}"},
		{"Project status", []string{"Ready; QA", "Now"}, "{Project status}: {Ready; QA}, Now"},
		{"Priority", []string{"P1 (urgent)"}, "Priority: {P1 (urgent)}"},
		{"Sprint", []string{"Wave:2"}, "Sprint: {Wave:2}"},
	}
	for _, tc := range tests {
		got := issueFilterQueryPart(issueFilter{Field: tc.field, Values: tc.choices})
		if got != tc.want {
			t.Errorf("%q %v: got %q, want %q", tc.field, tc.choices, got, tc.want)
		}
	}
}
