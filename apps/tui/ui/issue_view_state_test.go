package ui

import "testing"

func TestIssueNavigationRestoresFilterAndLocalFind(t *testing.T) {
	m := newIssuesModel(nil, nil)
	m.initContext("", "for: me #Unresolved", false)
	m.appliedFilters = []issueFilter{{Field: "Workflow", Values: []string{"In Progress"}}}
	m.query = m.fullIssueQuery()
	m.searchInput.SetValue("perf")
	m.lastSelectedIssueID = "DEMO-12"
	m.initContext("infra", "", false)
	if m.query != "" {
		t.Fatalf("new view inherited previous filter: %q", m.query)
	}
	m.initContext("", "for: me #Unresolved", true)
	if m.query != "(for: me #Unresolved) and Workflow: {In Progress}" {
		t.Fatalf("server filter not restored: %q", m.query)
	}
	if m.searchInput.Value() != "perf" || m.lastSelectedIssueID != "DEMO-12" {
		t.Fatalf("list context was lost: search=%q selected=%q", m.searchInput.Value(), m.lastSelectedIssueID)
	}
}
