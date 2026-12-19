package ui

import "testing"

func TestFuzzyRanking(t *testing.T) {
	values := []string{"Other", "Build completion", "COMP1002", "Compile artifacts"}
	got := fuzzyFilter(values, "comp", func(s string) string { return s })
	if len(got) != 3 || got[0] != "COMP1002" {
		t.Fatalf("unexpected matching order: %v", got)
	}
	if _, ok := fuzzyScore("cpl", "Completion"); !ok {
		t.Fatal("ordered-character match rejected")
	}
	if _, ok := fuzzyScore("cpl", "Project"); ok {
		t.Fatal("unrelated candidate matched")
	}
}
