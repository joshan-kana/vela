package ytcli

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAPIPathsEscapeIdentifiers(t *testing.T) {
	var requests []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r.RequestURI)
		w.WriteHeader(http.StatusOK)
		if strings.Contains(r.URL.Path, "/comments") {
			_, _ = w.Write([]byte(`[]`))
			return
		}
		_, _ = w.Write([]byte(`{}`))
	}))
	defer server.Close()

	client := &Client{baseURL: server.URL, token: "test-token", httpClient: server.Client()}
	if _, err := client.GetIssue("PROJ-1/../evil?x"); err != nil {
		t.Fatalf("GetIssue: %v", err)
	}
	if _, err := client.ListComments("PROJ-2/extra"); err != nil {
		t.Fatalf("ListComments: %v", err)
	}
	if err := client.DeleteAttachment("PROJ-3", "att/../../x"); err != nil {
		t.Fatalf("DeleteAttachment: %v", err)
	}
	if err := client.AddWorkItem("PROJ-4/extra", 0, 60, "", ""); err != nil {
		t.Fatalf("AddWorkItem: %v", err)
	}

	if len(requests) != 4 {
		t.Fatalf("captured %d requests, want 4", len(requests))
	}
	wantPrefixes := []string{
		"/api/issues/PROJ-1%2F..%2Fevil%3Fx?",
		"/api/issues/PROJ-2%2Fextra/comments?",
		"/api/issues/PROJ-3/attachments/att%2F..%2F..%2Fx",
		"/api/issues/PROJ-4%2Fextra/timeTracking/workItems",
	}
	for i, want := range wantPrefixes {
		if len(requests[i]) < len(want) || requests[i][:len(want)] != want {
			t.Errorf("request %d = %q, want prefix %q", i, requests[i], want)
		}
	}
}
