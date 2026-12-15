package ytcli

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestIssueChangesOnlySendsEditedFields(t *testing.T) {
	writes := 0
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			_, _ = w.Write([]byte(`{"id":"2-1","idReadable":"DEMO-1","summary":"Current","description":"Untouched","updated":1765000000}`))
		case http.MethodPost:
			writes++
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			_, _ = w.Write([]byte("{}"))
		}
	}))
	defer srv.Close()
	client := NewClient()
	client.SetCredentials(srv.URL, "test-token")
	edited := "Replacement"
	if err := client.UpdateIssueChanges("DEMO-1", IssueChanges{ExpectedUpdated: 1765000000, Description: &edited}); err != nil {
		t.Fatal(err)
	}
	if writes != 1 || len(body) != 1 || body["description"] != edited {
		t.Fatalf("unexpected fields sent during description edit: %+v, writes=%d", body, writes)
	}
	empty := ""
	if err := client.UpdateIssueChanges("DEMO-1", IssueChanges{ExpectedUpdated: 1765000000, Description: &empty}); err != nil {
		t.Fatal(err)
	}
	if body["description"] != "" {
		t.Fatal("clearing an optional description was lost")
	}
	if err := client.UpdateIssueChanges("DEMO-1", IssueChanges{ExpectedUpdated: 1765000001, Description: &edited}); err == nil {
		t.Fatal("stale form save was accepted")
	}
	if writes != 2 {
		t.Fatal("conflicting update reached YouTrack")
	}
}
