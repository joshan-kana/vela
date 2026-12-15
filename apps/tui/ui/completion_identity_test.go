package ui

import (
	"github.com/joshan-kana/vela/apps/tui/ytcli"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSuccessfulCommentFinishesLoadedIssue(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/issues/CASE-7/comments" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()
	client := ytcli.NewClient()
	client.SetCredentials(server.URL, "fixture")
	detail := newDetailModel(client, nil)
	detail.issueKey, detail.requestVersion = "CASE-7", 4
	detail.issue = &ytcli.Issue{IDReadable: "CASE-7"}
	detail.mode, detail.loading = modeCommentInput, true
	detail.commentInput.SetValue("fixture comment")
	cmd := submitCommentCmd(client.Snapshot(), "CASE-7", "", "fixture comment", nil, detail.requestIdentity())
	result := cmd()
	detail, _ = detail.Update(result)
	if detail.mode != modeNormal || !detail.loading || detail.requestVersion != 5 {
		t.Fatalf("successful comment did not leave composer and start refresh: mode=%v loading=%v generation=%d", detail.mode, detail.loading, detail.requestVersion)
	}
}

func TestSuccessfulFieldEditCarriesIssueAndGeneration(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			_, _ = w.Write([]byte(`{"idReadable":"CASE-7","updated":34}`))
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	client := ytcli.NewClient()
	client.SetCredentials(server.URL, "fixture")
	detail := newDetailModel(client, nil)
	detail.issueKey, detail.requestVersion = "CASE-7", 8
	detail.issue = &ytcli.Issue{IDReadable: "CASE-7", Updated: 34}
	detail.loading = false
	cmd := detail.submitFieldValue(ytcli.SelectedField{Name: "Impact", IssueType: "SingleEnumIssueCustomField", ValueType: "enum[1]", Values: []string{"Moderate"}})
	result, ok := cmd().(detailActionFinishedMsg)
	if !ok || result.err != nil || !detail.matchesRequest(result.requestKey, result.requestVersion, result.requestServer) {
		t.Fatalf("field edit result did not identify its own issue: %+v", result)
	}
}
