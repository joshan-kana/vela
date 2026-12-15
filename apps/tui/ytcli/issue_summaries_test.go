package ytcli

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestIssueListOnlyRequestsRowFields(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Method != http.MethodGet || r.URL.Path != "/api/issues" {
			t.Errorf("unexpected endpoint %s %s", r.Method, r.URL.Path)
		}
		fields := r.URL.Query().Get("fields")
		if strings.Contains(fields, "description") || strings.Contains(fields, "comments(") {
			t.Errorf("issue list requested heavy issue content: %q", fields)
		}
		if !strings.Contains(fields, "customFields(") || !strings.Contains(fields, "summary") {
			t.Errorf("list omitted fields needed for project-defined columns: %q", fields)
		}
		if r.URL.Query().Get("$skip") != "20" || r.URL.Query().Get("$top") != "20" {
			t.Errorf("pagination arguments lost: %v", r.URL.Query())
		}
		if got := r.URL.Query().Get("query"); got != "project: DEMO #Unresolved" {
			t.Errorf("query semantics changed: %q", got)
		}
		_ = json.NewEncoder(w).Encode([]Issue{{IDReadable: "DEMO-22", Summary: "Example"}})
	}))
	defer srv.Close()
	c := NewClient()
	c.SetCredentials(srv.URL, "fixture")
	issues, err := c.ListIssueSummaries("DEMO", "#Unresolved", 20, 20)
	if err != nil || len(issues) != 1 || calls != 1 {
		t.Fatalf("unexpected result: %+v, err=%v,calls=%d", issues, err, calls)
	}
}
