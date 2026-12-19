package ytcli

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestDeleteIssueLinkRequiresEveryIdentifierBeforeNetwork(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	client := NewClient()
	client.SetCredentials(server.URL, "synthetic")
	for _, ids := range [][3]string{
		{"", "link", "target"}, {"ISSUE-1", "", "target"},
		{"ISSUE-1", "  ", "target"}, {"ISSUE-1", "link", ""},
		{"ISSUE-1", "link", "  "},
	} {
		if err := client.DeleteIssueLink(ids[0], ids[1], ids[2]); err == nil ||
			!strings.Contains(err.Error(), "identifiers") {
			t.Fatalf("accepted invalid relationship identifiers %q: %v", ids, err)
		}
	}
	if requests.Load() != 0 {
		t.Fatalf("invalid relationships sent %d network requests", requests.Load())
	}
}
