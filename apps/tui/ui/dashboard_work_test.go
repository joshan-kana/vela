package ui

import (
	"github.com/joshan-kana/vela/apps/tui/config"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
	"testing"
)

func TestMyWorkUsesSavedQueryOrScopedExplicitPreference(t *testing.T) {
	cfg := &config.Config{MyWorkQueries: map[string]string{}}
	client := ytcli.NewClient()
	client.SetCredentials("https://fixture.example", "alice")
	m := newDashboardModel(client, cfg)
	views := []ytcli.SavedSearch{{Name: "Assigned", Query: "for: me #Unresolved"}, {Name: "My work", Query: "project: EX #Unresolved"}}
	queries, label := m.resolveWorkQueries(views)
	if len(queries) != 1 || queries[0] != "project: EX #Unresolved" || label != "My work" {
		t.Fatalf("ignored saved work view: %q %q", queries, label)
	}
	cfg.MyWorkQueries[client.AccountStorageKey()] = "project: OTHER"
	queries, _ = m.resolveWorkQueries(views)
	if len(queries) != 1 || queries[0] != "project: OTHER" {
		t.Fatalf("ignored scoped preference: %q", queries)
	}
	client.SetCredentials("https://fixture.example", "bob")
	queries, _ = m.resolveWorkQueries(views)
	if len(queries) != 1 || queries[0] != "project: EX #Unresolved" {
		t.Fatalf("work preference leaked across accounts: %q", queries)
	}
	queries, _ = m.resolveWorkQueries(nil)
	if len(queries) != 1 || queries[0] != "for: me #Unresolved" {
		t.Fatalf("fallback unexpectedly hides resolved issues: %q", queries)
	}
}

func TestMyWorkResultRejectsPreviousGenerationAndKeepsDashboardQueriesInSync(t *testing.T) {
	m := newDashboardModel(nil, nil)
	m.generation = 3
	m, _ = m.Update(dashboardWorkMsg{generation: 2, queries: []string{"old"}, issues: []ytcli.Issue{{IDReadable: "OLD-1"}}})
	if len(m.issues) != 0 {
		t.Fatal("stale home request changed current work")
	}
	m, _ = m.Update(dashboardWorkMsg{generation: 3, queries: []string{"project: NEW"}, label: "My work", issues: []ytcli.Issue{{IDReadable: "NEW-2"}}})
	if len(m.currentWorkQueries()) != 1 || m.currentWorkQueries()[0] != "project: NEW" || len(m.issues) != 1 {
		t.Fatalf("current work query not retained: %q", m.currentWorkQueries())
	}
}

func TestMyWorkUsesDefaultRatherThanPersonalSavedSearchNames(t *testing.T) {
	m := newDashboardModel(nil, nil)
	queries, label := m.resolveWorkQueries([]ytcli.SavedSearch{
		{Name: "Personal - Active", Query: "project: P #Unresolved"},
		{Name: "University - Active", Query: "project: U #Unresolved"},
	})
	if len(queries) != 1 || queries[0] != "for: me #Unresolved" ||
		label != "YouTrack · assigned unresolved" {
		t.Fatalf("personal saved-search naming changed defaults: %v, %q", queries, label)
	}
}
