package ytcli

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestListSavedSearches(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/savedQueries" || r.URL.Query().Get("$top") != "100" || r.URL.Query().Get("$skip") != "0" || r.Header.Get("Authorization") != "Bearer test-token" {
			t.Errorf("unexpected request %s", r.URL)
		}
		_, _ = w.Write([]byte(`[{"id":"2","name":"Zipped","query":"project: Z"},{"id":"1","name":"Active","query":"project: A #Unresolved"}]`))
	}))
	defer server.Close()
	client := &Client{baseURL: server.URL, token: "test-token", httpClient: server.Client()}
	searches, err := client.ListSavedSearches()
	if err != nil || len(searches) != 2 || searches[0].Name != "Zipped" || searches[1].Query != "project: A #Unresolved" {
		t.Fatalf("got %+v, %v", searches, err)
	}
}
