package ytcli

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestAssignIssuePreservesServerUserLoginExactly(t *testing.T) {
	actual := ""
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload struct {
			CustomFields []struct {
				Value struct {
					Login string `json:"login"`
				} `json:"value"`
			} `json:"customFields"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Error(err)
		}
		if len(payload.CustomFields) > 0 {
			actual = payload.CustomFields[0].Value.Login
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	client := NewClient()
	client.SetCredentials(server.URL, "fixture-token")
	login := "QA_User+Case@example.test"
	if err := client.AssignIssue("CASE-1", login); err != nil {
		t.Fatal(err)
	}
	if actual != login {
		t.Fatalf("server login altered: got %q, want %q", actual, login)
	}
}

func TestAnEnumLiterallyNamedNoRepoIsNeverCleared(t *testing.T) {
	gotValue := ""
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			_, _ = w.Write([]byte(`{"customFields":[{"name":"Some Enum","$type":"SingleEnumIssueCustomField","value":{"$type":"EnumBundleElement","name":"Existing"}}]}`))
			return
		}
		var req struct {
			CustomFields []struct {
				Value struct {
					Name string `json:"name"`
				} `json:"value"`
			} `json:"customFields"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
		}
		if len(req.CustomFields) > 0 {
			gotValue = req.CustomFields[0].Value.Name
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	client := NewClient()
	client.SetCredentials(server.URL, "fixture")
	if err := client.UpdateIssueCustomField("CASE-1", "Some Enum", "No repo"); err != nil {
		t.Fatal(err)
	}
	if gotValue != "No repo" {
		t.Fatalf("valid enum value was cleared: %q", gotValue)
	}
}

func TestQuickActionCustomFieldWritesUseYouTrackValueTypes(t *testing.T) {
	cases := []struct {
		name, fieldType, existing, value string
		fieldKind                        string
		want                             any
		clear                            bool
		unsupported                      bool
	}{
		{name: "user", fieldType: "SingleUserIssueCustomField", existing: `{"$type":"User","login":"old"}`, value: "alice", want: map[string]any{"login": "alice"}},
		{name: "unassigned user", fieldType: "SingleUserIssueCustomField", existing: `null`, value: "alice", want: map[string]any{"login": "alice"}},
		{name: "group", fieldType: "SingleGroupIssueCustomField", existing: `null`, value: "editors", want: map[string]any{"name": "editors"}},
		{name: "text", fieldType: "TextIssueCustomField", existing: `null`, value: "Some description", want: map[string]any{"text": "Some description"}},
		{name: "period", fieldType: "PeriodIssueCustomField", existing: `null`, value: "2h", want: map[string]any{"$type": "PeriodValue", "presentation": "2h"}},
		{name: "mixed period", fieldType: "PeriodIssueCustomField", existing: `null`, value: "1h30m", want: map[string]any{"$type": "PeriodValue", "presentation": "1h 30m"}},
		{name: "enum", fieldType: "SingleEnumIssueCustomField", existing: `{"$type":"EnumBundleElement","name":"Old"}`, value: "New", want: map[string]any{"$type": "EnumBundleElement", "name": "New"}},
		{name: "integer", fieldType: "SimpleIssueCustomField", fieldKind: "integer", existing: `null`, value: "41", want: float64(41)},
		{name: "float", fieldType: "SimpleIssueCustomField", fieldKind: "float", existing: `null`, value: "2.5", want: float64(2.5)},
		{name: "string", fieldType: "SimpleIssueCustomField", fieldKind: "string", existing: `null`, value: "example", want: "example"},
		{name: "date", fieldType: "DateIssueCustomField", existing: `null`, value: "2026-12-14", want: float64(time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC).UnixMilli())},
		{name: "date and time", fieldType: "SimpleIssueCustomField", fieldKind: "date and time", existing: `null`, value: "2026-12-14T12:00:00Z", want: float64(time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC).UnixMilli())},
		{name: "clear user", fieldType: "SingleUserIssueCustomField", existing: `null`, clear: true},
		{name: "unsupported multi", fieldType: "MultiEnumIssueCustomField", existing: `null`, value: "X", unsupported: true},
		{name: "unsupported scalar type", fieldType: "SimpleIssueCustomField", existing: `null`, value: "2.0", unsupported: true},
		{name: "invalid integer", fieldType: "SimpleIssueCustomField", fieldKind: "integer", existing: `null`, value: "invalid", unsupported: true},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			writes := 0
			var actual any
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.Method {
				case http.MethodGet:
					if !strings.Contains(r.URL.Query().Get("fields"), "login") {
						t.Error("request omitted YouTrack user login")
					}
					_, _ = w.Write([]byte(fmt.Sprintf(`{"customFields":[{"name":"Custom","$type":%q,"value":%s,"projectCustomField":{"field":{"fieldType":{"id":%q}}}}]}`, tt.fieldType, tt.existing, tt.fieldKind)))
				case http.MethodPost:
					writes++
					var request struct {
						CustomFields []struct {
							Type  string `json:"$type"`
							Value any    `json:"value"`
						} `json:"customFields"`
					}
					if err := json.NewDecoder(r.Body).Decode(&request); err != nil || len(request.CustomFields) != 1 {
						t.Errorf("bad write payload: %v %+v", err, request)
						return
					}
					if request.CustomFields[0].Type != tt.fieldType {
						t.Errorf("wrong custom field type %q", request.CustomFields[0].Type)
					}
					actual = request.CustomFields[0].Value
					w.WriteHeader(http.StatusOK)
				default:
					t.Errorf("unexpected request method %s", r.Method)
				}
			}))
			defer server.Close()
			client := NewClient()
			client.SetCredentials(server.URL, "fixture")
			err := client.UpdateIssueCustomField("CASE-1", "Custom", tt.value)
			if tt.unsupported {
				if err == nil || writes != 0 || !DefinitelyRejected(err) {
					t.Fatalf("unsupported field dispatched an unsafe or uncertain write: %v, posts=%d", err, writes)
				}
				return
			}
			if err != nil || writes != 1 {
				t.Fatalf("expected one valid write, got %d: %v", writes, err)
			}
			if tt.clear {
				if actual != nil {
					t.Fatalf("field was not cleared: %#v", actual)
				}
			} else if !reflect.DeepEqual(actual, tt.want) {
				t.Fatalf("field value %#v differs from YouTrack format %#v", actual, tt.want)
			}
		})
	}
}
