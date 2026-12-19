package ytcli

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestStateUpdateUsesProjectFieldType(t *testing.T) {
	var posted map[string]interface{}
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"customFields":[{"id":"92-5","name":"Status","$type":"StateIssueCustomField","value":{"$type":"StateBundleElement","name":"Review"}}]}`))
		case http.MethodPost:
			if err := json.NewDecoder(r.Body).Decode(&posted); err != nil {
				t.Errorf("invalid POST body: %v", err)
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"id":"1"}`))
		}
	})
	server := httptest.NewServer(handler)
	defer server.Close()
	client := &Client{baseURL: server.URL, token: "fake-test-token", httpClient: server.Client()}
	if err := client.UpdateIssueState("DEMO-2", "Planned"); err != nil {
		t.Fatal(err)
	}
	fields, ok := posted["customFields"].([]interface{})
	if !ok || len(fields) != 1 {
		t.Fatalf("missing custom fields: %#v", posted)
	}
	field := fields[0].(map[string]interface{})
	if field["name"] != "Status" || field["$type"] != "StateIssueCustomField" {
		t.Errorf("wrong state field payload: %#v", field)
	}
	value := field["value"].(map[string]interface{})
	if value["$type"] != "StateBundleElement" || value["name"] != "Planned" {
		t.Errorf("wrong state value: %#v", value)
	}
}
