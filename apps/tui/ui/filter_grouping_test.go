package ui

import (
	"net/http"
	"net/http/httptest"
	"sort"
	"sync"
	"testing"

	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

func TestSchemaFiltersKeepSavedQueryAsOneOperand(t *testing.T) {
	cases := []struct {
		base string
		want string
	}{
		{base: "project: ALPHA or project: BETA", want: "(project: ALPHA or project: BETA) and Priority: High and State: Review"},
		{base: "(project: ALPHA or project: BETA) and #Unresolved", want: "((project: ALPHA or project: BETA) and #Unresolved) and Priority: High and State: Review"},
		{base: "project: ALPHA sort by: updated desc", want: "(project: ALPHA sort by: updated desc) and Priority: High and State: Review"},
		{base: "", want: "Priority: High and State: Review"},
	}
	filters := []issueFilter{{Field: "Priority", Values: []string{"High"}}, {Field: "State", Values: []string{"Review"}}}
	for _, tc := range cases {
		if got := queryWithFilters(tc.base, filters); got != tc.want {
			t.Errorf("base %q: want %q, got %q", tc.base, tc.want, got)
		}
		if got := queryWithFilters(tc.base, nil); got != tc.base {
			t.Errorf("empty filters altered %q to %q", tc.base, got)
		}
	}
}

func TestMyWorkFilterRequestsPreserveEachSavedSourceAndCanClear(t *testing.T) {
	var mu sync.Mutex
	queries := []string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/issues" {
			http.NotFound(w, r)
			return
		}
		mu.Lock()
		queries = append(queries, r.URL.Query().Get("query"))
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[]`))
	}))
	defer server.Close()
	client := ytcli.NewClient()
	client.SetCredentials(server.URL, "fixture")
	m := newIssuesModel(client, nil)
	m.workMode = true
	m.workQueries = []string{"project: ALPHA or project: BETA", "project: GAMMA sort by: updated desc"}
	m.appliedFilters = []issueFilter{{Field: "State", Values: []string{"Review"}}}
	msg := m.loadIssuesCmd()().(issuesDataMsg)
	if msg.err != nil {
		t.Fatal(msg.err)
	}
	mu.Lock()
	got := append([]string(nil), queries...)
	queries = nil
	mu.Unlock()
	want := []string{"(project: ALPHA or project: BETA) and State: Review", "(project: GAMMA sort by: updated desc) and State: Review"}
	if len(got) != len(want) {
		t.Fatalf("expected %d source queries, got %v", len(want), got)
	}
	sort.Strings(got)
	sort.Strings(want)
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("query %d: %q, wanted %q", i, got[i], want[i])
		}
	}
	for i := range m.workQueries {
		if m.workQueries[i] == want[i] {
			t.Fatal("outbound filters mutated the saved source")
		}
	}
	m.appliedFilters = nil
	msg = m.loadIssuesCmd()().(issuesDataMsg)
	if msg.err != nil {
		t.Fatal(msg.err)
	}
	mu.Lock()
	got = append([]string(nil), queries...)
	mu.Unlock()
	sort.Strings(got)
	sortedSources := append([]string(nil), m.workQueries...)
	sort.Strings(sortedSources)
	if len(got) != 2 || got[0] != sortedSources[0] || got[1] != sortedSources[1] {
		t.Fatalf("clearing filters did not restore exact saved sources: %#v", got)
	}
}
