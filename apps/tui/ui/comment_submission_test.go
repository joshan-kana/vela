package ui

import (
	"github.com/joshan-kana/vela/apps/tui/ytcli"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCommentFailureRetainsTextAndDoesNotRepeatUploadedFiles(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	uploads, comments := 0, 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/issues/DEMO-1/attachments" {
			uploads++
			_, _ = w.Write([]byte("{}"))
			return
		}
		if r.URL.Path == "/api/issues/DEMO-1/comments" {
			comments++
			if comments == 1 {
				http.Error(w, "temporarily unavailable", http.StatusServiceUnavailable)
			} else {
				_, _ = w.Write([]byte("{}"))
			}
			return
		}
		t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
	}))
	defer srv.Close()
	client := ytcli.NewClient()
	client.SetCredentials(srv.URL, "test-token")
	model := newDetailModel(client, nil)
	model.width = 100
	model.height = 35
	model.issue = &ytcli.Issue{IDReadable: "DEMO-1", Summary: "Example"}
	model.issueKey = "DEMO-1"
	model.mode = modeCommentInput
	model.commentInput.SetValue("Keep my draft on failure")
	model.pastedCommentImages = []SelectedFile{{Name: "diagram.png", Bytes: []byte("png-data")}}
	first := submitCommentCmd(client, "DEMO-1", "", "Keep my draft on failure", model.pastedCommentImages, detailRequest{key: "DEMO-1", server: client.GetConfiguredBaseURL()})()
	msg, ok := first.(detailActionFinishedMsg)
	if !ok || msg.err == nil || len(msg.uploaded) != 1 {
		t.Fatalf("expected partial success: %+v", first)
	}
	model, _ = model.Update(msg)
	if model.mode != modeCommentInput || model.commentInput.Value() != "Keep my draft on failure" || len(model.pastedCommentImages) != 0 {
		t.Fatal("failed comment lost its draft or queued duplicate upload")
	}
	retry := submitCommentCmd(client, "DEMO-1", "", model.commentInput.Value(), model.pastedCommentImages, detailRequest{key: "DEMO-1", server: client.GetConfiguredBaseURL()})()
	retried, ok := retry.(detailActionFinishedMsg)
	if !ok || retried.err != nil {
		t.Fatalf("comment retry failed: %v", retry)
	}
	if uploads != 1 || comments != 2 {
		t.Fatalf("retry duplicated attachments or comments: uploads=%d comments=%d", uploads, comments)
	}
}
