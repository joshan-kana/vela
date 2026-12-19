package ui

import (
	"encoding/json"
	"fmt"
	tea "github.com/charmbracelet/bubbletea"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

func TestMyWorkFetchUnionsPagedSourcesWithoutDuplicates(t *testing.T) {
	first := []string{"ONE-1", "SHARED-2", "ONE-3"}
	second := []string{"SHARED-2", "TWO-4", "TWO-5"}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query().Get("query")
		var candidates []string
		switch q {
		case "project: ONE":
			candidates = first
		case "project: TWO":
			candidates = second
		default:
			t.Errorf("unexpected search %q", q)
			http.Error(w, "unexpected query", http.StatusBadRequest)
			return
		}
		skip, _ := strconv.Atoi(r.URL.Query().Get("$skip"))
		top, _ := strconv.Atoi(r.URL.Query().Get("$top"))
		if top > 20 || top < 1 {
			t.Errorf("bad page size %d", top)
		}
		if skip > len(candidates) {
			skip = len(candidates)
		}
		end := min(skip+top, len(candidates))
		records := make([]map[string]string, 0, end-skip)
		for _, id := range candidates[skip:end] {
			records = append(records, map[string]string{"id": id, "idReadable": id, "summary": fmt.Sprintf("Issue %s", id)})
		}
		if err := json.NewEncoder(w).Encode(records); err != nil {
			t.Error(err)
		}
	}))
	defer server.Close()
	client := ytcli.NewClient()
	client.SetCredentials(server.URL, "fixture")
	issues, err := fetchWorkIssues(client, []string{"project: ONE", "project: TWO"}, 10, 2)
	if err != nil {
		t.Fatal(err)
	}
	expected := []string{"ONE-1", "SHARED-2", "ONE-3", "TWO-4", "TWO-5"}
	if len(issues) != len(expected) {
		t.Fatalf("received %d instead of 5 distinct issues: %+v", len(issues), issues)
	}
	for i, issue := range issues {
		if issue.IDReadable != expected[i] {
			t.Errorf("at %d: got %s want %s", i, issue.IDReadable, expected[i])
		}
	}
	m := newIssuesModel(client, nil)
	cmd := m.initMyWork([]string{"project: ONE", "project: TWO"}, false)
	msg := cmd().(issuesDataMsg)
	m, _ = m.Update(msg)
	if !m.loadedAll || len(m.issues) != 5 {
		t.Fatalf("My Work list did not load exactly the union: %d, loadedAll=%t", len(m.issues), m.loadedAll)
	}
}

// Restoring My Work must not use the fallback before saved searches load.
// The standalone issue list owns discovery when it is launched before Home.
func TestRestoredMyWorkResolvesSearchesWithoutDashboard(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/savedQueries":
			_, _ = w.Write([]byte(`[{"id":"1","name":"My Work","query":"project: P"},{"id":"2","name":"Learning","query":"project: L"}]`))
		case "/api/issues":
			switch r.URL.Query().Get("query") {
			case "project: P":
				_, _ = w.Write([]byte(`[{"id":"P-1","idReadable":"P-1","summary":"Personal task"}]`))
			case "project: L":
				_, _ = w.Write([]byte(`[{"id":"L-2","idReadable":"L-2","summary":"Learning task"}]`))
			default:
				t.Errorf("unexpected restored work query %q", r.URL.Query().Get("query"))
				http.Error(w, "unexpected query", 400)
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	client := ytcli.NewClient()
	client.SetCredentials(server.URL, "account-a")
	m := newIssuesModel(client, nil)
	result := m.initMyWork(nil, false)()
	msg, ok := result.(issuesDataMsg)
	if !ok {
		t.Fatalf("unexpected result %#v", result)
	}
	if len(msg.workQueries) != 1 || len(msg.issues) != 1 || msg.err != nil {
		t.Fatalf("restored work did not use the saved My Work source: %#v", msg)
	}
	m, _ = m.Update(msg)
	if !m.workMode || len(m.workQueries) != 1 || len(m.issues) != 1 || !m.loadedAll {
		t.Fatalf("restored work did not retain resolved source: %+v", m)
	}
}

func TestWorkFiltersAreAppliedOnlyToRequestsAndCanBeCleared(t *testing.T) {
	queries := []string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		queries = append(queries, r.URL.Query().Get("query"))
		_, _ = w.Write([]byte(`[]`))
	}))
	defer server.Close()
	client := ytcli.NewClient()
	client.SetCredentials(server.URL, "fixture")
	m := newIssuesModel(client, nil)
	m.workMode, m.query = true, "my-work"
	m.workQueries = []string{"project: ONE"}
	m.appliedFilters = []issueFilter{{Field: "Priority", Values: []string{"High"}}}
	msg := m.loadIssuesCmd()().(issuesDataMsg)
	if msg.err != nil {
		t.Fatal(msg.err)
	}
	m, _ = m.Update(msg)
	if len(m.workQueries) != 1 || m.workQueries[0] != "project: ONE" {
		t.Fatalf("server filters polluted saved query: %#v", m.workQueries)
	}
	m.appliedFilters = nil
	msg = m.loadIssuesCmd()().(issuesDataMsg)
	if msg.err != nil {
		t.Fatal(msg.err)
	}
	if len(queries) != 2 || queries[0] != "(project: ONE) and Priority: High" || queries[1] != "project: ONE" {
		t.Fatalf("clearing filters did not restore base query: %#v", queries)
	}
}

func TestWorkSourcesAllAppearWhenFirstSourceReachesLimit(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var records []map[string]string
		switch r.URL.Query().Get("query") {
		case "project: MAIN":
			for i := 0; i < 10; i++ {
				id := fmt.Sprintf("M-%d", i)
				records = append(records, map[string]string{"id": id, "idReadable": id})
			}
		case "project: SECOND":
			records = []map[string]string{{"id": "S-1", "idReadable": "S-1"}}
		default:
			t.Errorf("unexpected query: %s", r.URL.Query().Get("query"))
		}
		skip, _ := strconv.Atoi(r.URL.Query().Get("$skip"))
		top, _ := strconv.Atoi(r.URL.Query().Get("$top"))
		if skip >= len(records) {
			records = nil
		} else {
			records = records[skip:min(skip+top, len(records))]
		}
		if err := json.NewEncoder(w).Encode(records); err != nil {
			t.Error(err)
		}
	}))
	defer server.Close()
	client := ytcli.NewClient()
	client.SetCredentials(server.URL, "fixture")
	issues, err := fetchWorkIssues(client, []string{"project: MAIN", "project: SECOND"}, 10, 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(issues) != 11 || issues[10].IDReadable != "S-1" {
		t.Fatalf("later source was hidden by first source's cap: %#v", issues)
	}
}

func TestMyWorkDiscoveryFailureNeverSubstitutesFallback(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/savedQueries":
			http.Error(w, "temporarily unavailable", http.StatusServiceUnavailable)
		case "/api/admin/projects":
			_, _ = w.Write([]byte(`[]`))
		default:
			t.Errorf("made unexpected fallback request: %s", r.URL.String())
			http.Error(w, "unexpected", http.StatusBadRequest)
		}
	}))
	defer server.Close()
	client := ytcli.NewClient()
	client.SetCredentials(server.URL, "fixture")
	dashboard := newDashboardModel(client, nil)
	cmds := dashboard.loadDataCmd()().(tea.BatchMsg)
	for _, cmd := range cmds {
		if msg, ok := cmd().(dashboardWorkMsg); ok {
			if msg.issuesErr == nil || len(msg.queries) != 0 || len(msg.issues) != 0 {
				t.Fatalf("failed discovery silently loaded fallback: %#v", msg)
			}
		}
	}
	m := newIssuesModel(client, nil)
	msg := m.initMyWork(nil, false)().(issuesDataMsg)
	if msg.err == nil || len(msg.issues) != 0 {
		t.Fatalf("restored My Work swallowed discovery error: %#v", msg)
	}
}

func TestMyWorkNavigationRetriesFailedDashboardDiscovery(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/savedQueries" {
			http.Error(w, "temporarily unavailable", http.StatusServiceUnavailable)
			return
		}
		http.Error(w, "unexpected fallback request", http.StatusBadRequest)
	}))
	defer server.Close()
	client := ytcli.NewClient()
	client.SetCredentials(server.URL, "fixture")
	m := newDashboardModel(client, nil)
	m.loadingSaved = false
	m.savedErr = fmt.Errorf("saved searches unavailable")
	if queries := m.currentWorkQueries(); len(queries) != 0 {
		t.Fatalf("dashboard fell back after discovery failed: %#v", queries)
	}
	list := newIssuesModel(client, nil)
	result := list.initMyWork(m.currentWorkQueries(), false)().(issuesDataMsg)
	if result.err == nil || len(result.issues) != 0 {
		t.Fatalf("standalone list used fallback instead of retrying discovery: %#v", result)
	}
}
