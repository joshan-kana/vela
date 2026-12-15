package ytcli

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestProjectChoiceFieldsPreserveTypesAndUseOneCachedSchema(t *testing.T) {
	requests := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		w.Header().Set("Content-Type", "application/json")
		if r.Header.Get("Authorization") != "Bearer local-test" {
			t.Errorf("missing bearer auth")
		}
		switch r.URL.Path {
		case "/api/admin/projects":
			_, _ = w.Write([]byte(`[{"id":"0-4","shortName":"demo","name":"Example project"}]`))
		case "/api/admin/projects/0-4/customFields":
			fields := r.URL.Query().Get("fields")
			for _, required := range []string{"field(name,fieldType(id))", "defaultValues(id,name,login)", "condition(field(field(name)),values(name),showForNullValue)"} {
				if !strings.Contains(fields, required) {
					t.Errorf("schema projection omitted %q", required)
				}
			}
			_, _ = w.Write([]byte(`[
    {"canBeEmpty":false,"defaultValues":[{"name":"Approved"}],"field":{"name":"Workflow","fieldType":{"id":"state[1]"}},"bundle":{"values":[{"name":"Approved"},{"name":"Shipped"}]}},
    {"field":{"name":"Tags","fieldType":{"id":"enum[*]"}},"bundle":{"values":[{"name":"Frontend"},{"name":"Backend"},{"name":"Old","archived":true}]}},
    {"field":{"name":"Deadline","fieldType":{"id":"date and time"}}}
   ]`))
		default:
			t.Errorf("unexpected endpoint %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	client := &Client{baseURL: srv.URL, token: "local-test", httpClient: srv.Client()}
	for i := 0; i < 2; i++ {
		fields, err := client.GetProjectChoiceFields("demo")
		if err != nil {
			t.Fatal(err)
		}
		if len(fields) != 3 || !fields[0].Required || len(fields[0].DefaultValues) != 1 || fields[0].DefaultValues[0] != "Approved" || fields[0].IssueType != "StateIssueCustomField" || !fields[1].Multi || len(fields[1].Options) != 2 || !fields[2].Date || fields[2].IssueType != "SimpleIssueCustomField" {
			t.Fatalf("wrong field schema: %+v", fields)
		}
	}
	if requests != 2 {
		t.Fatalf("expected one project and one field request across two calls, got %d", requests)
	}
}
func TestProjectFieldCacheExpiresOnServerSchemaChange(t *testing.T) {
	requests := 0
	value := "Open"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/admin/projects":
			_, _ = w.Write([]byte(`[{"id":"project-5","shortName":"FLEX"}]`))
		case "/api/admin/projects/project-5/customFields":
			requests++
			_, _ = fmt.Fprintf(w, `[{"field":{"name":"Workflow","fieldType":{"id":"state[1]"}},"bundle":{"values":[{"name":%q}]}}]`, value)
		default:
			t.Errorf("unexpected request %s", r.URL.Path)
			http.Error(w, "not found", 404)
		}
	}))
	defer server.Close()
	client := NewClient()
	client.SetCredentials(server.URL, "fixture")
	check := func(expected string) {
		t.Helper()
		fields, err := client.GetProjectChoiceFields("FLEX")
		if err != nil || len(fields) != 1 || len(fields[0].Options) != 1 || fields[0].Options[0] != expected {
			t.Fatalf("schema didn't reflect expected server state %q: %+v error=%v", expected, fields, err)
		}
	}
	check("Open")
	value = "Ready"
	check("Open")
	if requests != 1 {
		t.Fatalf("short-lived cache made %d schema calls", requests)
	}
	client.choiceCache.mu.Lock()
	client.choiceCache.fetchedAt["FLEX"] = time.Now().Add(-10 * time.Minute)
	client.choiceCache.mu.Unlock()
	check("Ready")
	if requests != 2 {
		t.Fatalf("expired schema wasn't refreshed: %d calls", requests)
	}
}

func TestSelectedFieldPayload(t *testing.T) {
	cases := []struct {
		field SelectedField
		want  interface{}
	}{
		{SelectedField{Name: "Workflow", IssueType: "StateIssueCustomField", Values: []string{"Approved"}}, map[string]string{"name": "Approved"}},
		{SelectedField{Name: "Tags", IssueType: "MultiEnumIssueCustomField", Values: []string{"Frontend", "Backend"}}, []map[string]string{{"name": "Frontend"}, {"name": "Backend"}}},
	}
	for _, test := range cases {
		payload := selectedFieldPayload(test.field)
		got, _ := json.Marshal(payload["value"])
		want, _ := json.Marshal(test.want)
		if string(got) != string(want) {
			t.Errorf("%s: value = %s, want %s", test.field.Name, got, want)
		}
	}
	date := int64(1797014400000)
	if got := selectedFieldPayload(SelectedField{Name: "Deadline", IssueType: "SimpleIssueCustomField", DateValue: &date})["value"]; got != date {
		t.Errorf("date value %v", got)
	}
	if got := selectedFieldPayload(SelectedField{Name: "Deadline", IssueType: "SimpleIssueCustomField"})["value"]; got != nil {
		t.Errorf("date not cleared: %v", got)
	}
}

func TestConditionalFieldRulesAndUnsupportedTypes(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/admin/projects":
			_, _ = w.Write([]byte(`[{"id":"0-7","shortName":"EX","name":"Example"}]`))
		case "/api/admin/projects/0-7/customFields":
			_, _ = w.Write([]byte(`[
             {"canBeEmpty":false,"field":{"name":"Category","fieldType":{"id":"enum[1]"}},"bundle":{"values":[{"name":"Bug"},{"name":"Feature"}]}},
             {"canBeEmpty":false,"field":{"name":"Severity","fieldType":{"id":"enum[1]"}},"condition":{"field":{"field":{"name":"Category"}},"values":[{"name":"Bug"}],"showForNullValue":false},"bundle":{"values":[{"name":"Critical"}]}},
             {"canBeEmpty":true,"field":{"name":"External","fieldType":{"id":"vendor-specific"}}}
            ]`))
		default:
			t.Errorf("unexpected route %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	client := NewClient()
	client.SetCredentials(srv.URL, "fixture")
	fields, err := client.GetProjectChoiceFields("EX")
	if err != nil {
		t.Fatal(err)
	}
	if len(fields) != 3 {
		t.Fatalf("schema fields unexpectedly disappeared: %+v", fields)
	}
	severity := fields[1]
	if severity.Condition == nil || severity.Condition.Controller != "Category" || !severity.Required {
		t.Fatalf("missing conditional field information: %+v", severity)
	}
	if severity.VisibleFor(map[string][]string{"Category": {"Feature"}}) {
		t.Fatal("conditional field visible for wrong value")
	}
	if !severity.VisibleFor(map[string][]string{"Category": {"Bug"}}) {
		t.Fatal("conditional field hidden for matching value")
	}
	if severity.VisibleFor(nil) {
		t.Fatal("unmatched conditional field should be hidden")
	}
	if !fields[2].Unsupported {
		t.Fatal("unknown YouTrack field type was silently skipped")
	}
}
