package ui

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

func TestPendingAttachmentsRecoverAfterPartialIssueSave(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	uploaded := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && strings.Contains(r.URL.Path, "attachments") {
			uploaded++
			_, _ = w.Write([]byte("{}"))
			return
		}
		if r.Method == http.MethodGet && strings.Contains(r.URL.Path, "api/issues/") {
			_, _ = w.Write([]byte(`{"idReadable":"EX-7","summary":"Task","updated":123}`))
			return
		}
		t.Errorf("unexpected API path: %s %s", r.Method, r.URL.Path)
	}))
	defer srv.Close()
	client := ytcli.NewClient()
	client.SetCredentials(srv.URL, "test")
	files := []SelectedFile{
		{Name: "same.png", Bytes: []byte("first")},
		{Name: "same.png", Bytes: []byte("second")},
		{Name: "last.png", Bytes: []byte("third")},
	}
	m := newFormModel(client, nil)
	m.setupForm("EX")
	m.pastedImages = files
	m.loading = true
	// The issue itself was saved and first file succeeded before the
	// second upload failed. We must never create another issue to retry.
	partial := formSubmittedMsg{
		generation: m.generation, issueID: "EX-7", baseSaved: true, uploaded: []string{"same.png"},
		err: fmt.Errorf("simulated failure uploading second attachment"),
	}
	m, _ = m.Update(partial)
	if m.completedIssueID != "EX-7" || !m.errPopupShow {
		t.Fatal("partial save did not preserve the saved issue identity")
	}
	if len(m.pastedImages) != 2 || m.pastedImages[0].Name != "same.png" {
		t.Fatalf("partial upload accidentally removed same-named pending file: %+v", m.pastedImages)
	}
	pending, err := readPendingAttachments(client, "EX-7")
	if err != nil || len(pending) != 2 {
		t.Fatalf("pending attachments were not saved: %v %+v", err, pending)
	}

	detail := newDetailModel(client, nil)
	detail.width = 105
	detail.height = 33
	detail.issueKey = "EX-7"
	detail.issue = &ytcli.Issue{IDReadable: "EX-7", Summary: "Task"}
	detail.loading = false
	detail.loadPendingUploads()
	if len(detail.pendingUploads) != 2 {
		t.Fatal("pending files were not recovered in Issue Detail")
	}
	next, cmd := detail.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("U")})
	detail = next
	if cmd == nil {
		t.Fatal("manual pending upload retry did not run")
	}
	response, ok := cmd().(detailPendingUploadResultMsg)
	if !ok || response.err != nil || len(response.uploaded) != 2 {
		t.Fatalf("retry failed: %+v", response)
	}
	detail, _ = detail.Update(response)
	remaining, err := readPendingAttachments(client, "EX-7")
	if err != nil || len(remaining) != 0 {
		t.Fatalf("successful uploads left pending duplicate work: %+v err=%v", remaining, err)
	}
	if uploaded != 2 {
		t.Fatalf("retry uploaded unexpected number of files: %d", uploaded)
	}
}
