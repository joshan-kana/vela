package ytcli

import "testing"

func TestIssueStateAndResolutionFollowServerSemantics(t *testing.T) {
	resolvedAt := int64(1765900000000)
	issue := Issue{
		IDReadable: "EX-12",
		Resolved:   &resolvedAt,
		CustomFields: []CustomField{
			{Name: "Workflow", Type: "StateIssueCustomField", Value: map[string]any{"name": "Awaiting review"}},
		},
	}
	if state := issue.State(); state != "Awaiting review" {
		t.Fatalf("state label inferred rather than using the actual state-type field: %q", state)
	}
	if !issue.IsResolved() {
		t.Fatal("resolved timestamp ignored")
	}
	issue.Resolved = nil
	if issue.IsResolved() {
		t.Fatal("null resolved timestamp must mean unresolved")
	}
	noState := Issue{IDReadable: "EX-13"}
	if noState.State() != "" || noState.Priority() != "" || noState.Type() != "" {
		t.Fatalf("missing issue metadata was synthesized: state=%q priority=%q type=%q", noState.State(), noState.Priority(), noState.Type())
	}
}

func TestParentAndSubtasksUseNativeYouTrackRelationships(t *testing.T) {
	issue := Issue{
		Parent:   &IssueLink{Issues: []Issue{{IDReadable: "EX-1"}}},
		Subtasks: &IssueLink{Issues: []Issue{{IDReadable: "EX-3"}, {IDReadable: "EX-4"}}},
		Links:    []IssueLink{{LinkType: &IssueLinkType{Name: "Localized arbitrary relationship"}, Issues: []Issue{{IDReadable: "EX-99"}}}},
	}
	parents := issue.Parents()
	children := issue.Children()
	if len(parents) != 1 || parents[0].IDReadable != "EX-1" || len(children) != 2 || children[0].IDReadable != "EX-3" {
		t.Fatalf("issue hierarchy depended on label names: parents=%+v children=%+v", parents, children)
	}
}
