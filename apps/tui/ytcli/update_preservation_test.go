package ytcli

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestUpdateIssueDoesNotClearAnUnspecifiedAssignee(t *testing.T) {
	var payload struct {
		CustomFields []struct {
			Name  string `json:"name"`
			Value any    `json:"value"`
		} `json:"customFields"`
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Error(err)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	client := &Client{baseURL: server.URL, token: "local-test", httpClient: server.Client()}
	if err := client.UpdateIssue("DEMO-4", "Summary", "Description", "", "", "", SelectedField{Name: "Workflow", IssueType: "StateIssueCustomField", Values: []string{"In Progress"}}); err != nil {
		t.Fatal(err)
	}
	if len(payload.CustomFields) != 1 || payload.CustomFields[0].Name != "Workflow" {
		t.Fatalf("unrelated field modified: %+v", payload.CustomFields)
	}
	if err := client.UpdateIssue("DEMO-4", "Summary", "Description", "", "", "unassigned"); err != nil {
		t.Fatal(err)
	}
	if len(payload.CustomFields) != 1 || payload.CustomFields[0].Name != "Assignee" || payload.CustomFields[0].Value != nil {
		t.Fatalf("explicit unassignment not applied: %+v", payload.CustomFields)
	}
}
