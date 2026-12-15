package ytcli

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFieldUpdateSendsOnlyChosenCustomFieldAndChecksRevision(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	var sent map[string]any
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case "GET":
			_, _ = w.Write([]byte(`{"id":"1","idReadable":"TEST-2","summary":"Current title","description":"Current body","updated":2026}`))
		case "POST":
			calls++
			if err := json.NewDecoder(r.Body).Decode(&sent); err != nil {
				t.Error(err)
			}
			_, _ = w.Write([]byte("{}"))
		}
	}))
	defer srv.Close()
	client := NewClient()
	client.SetCredentials(srv.URL, "fixture-token")
	err := client.UpdateIssueField("TEST-2", 2026, SelectedField{Name: "Workflow", IssueType: "StateIssueCustomField", ValueType: "state[1]", Values: []string{"In Progress"}})
	if err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("expected one update, got %d", calls)
	}
	if len(sent) != 1 || sent["customFields"] == nil {
		t.Fatalf("update sent unrelated fields: %#v", sent)
	}
	payload, _ := json.Marshal(sent)
	if strings.Contains(string(payload), "Current title") || strings.Contains(string(payload), "Current body") {
		t.Fatal("stale title or body was sent")
	}
	if err := client.UpdateIssueField("TEST-2", 2025, SelectedField{Name: "Workflow", IssueType: "StateIssueCustomField", Values: []string{"Done"}}); err == nil {
		t.Fatal("stale edit was accepted")
	}
	if calls != 1 {
		t.Fatal("conflicting edit reached POST")
	}
}
