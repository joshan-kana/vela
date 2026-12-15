package ui

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

func TestLostAttachmentAcknowledgementBlocksAllRetriesUntilInspection(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	var postCount atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || !strings.Contains(r.URL.Path, "/api/issues/FILE-3/attachments") {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			http.Error(w, "unexpected", 404)
			return
		}
		if postCount.Add(1) == 1 {
			conn, _, err := w.(http.Hijacker).Hijack()
			if err != nil {
				t.Error(err)
				return
			}
			_ = conn.Close()
			return
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{}`))
	}))
	defer server.Close()
	client := ytcli.NewClient()
	client.SetCredentials(server.URL, "fixture-user")
	images := []SelectedFile{{Name: "photo.png", Bytes: []byte("example image")}}
	completed, err := uploadSelectedFiles(client, "FILE-3", images)
	if err == nil || len(completed) != 0 || postCount.Load() != 1 {
		t.Fatalf("expected ambiguous first upload: %v %v %d", completed, err, postCount.Load())
	}
	intent, exists, err := readAttachmentIntent(client, "FILE-3")
	if err != nil || !exists || intent.Filename != "photo.png" || intent.Digest == "" {
		t.Fatalf("attachment intent not durable after lost response: %+v %v %v", intent, exists, err)
	}
	completed, err = uploadSelectedFiles(client, "FILE-3", images)
	if !errors.Is(err, errAttachmentOutcomeUnknown) || len(completed) != 0 || postCount.Load() != 1 {
		t.Fatal("automatic retry duplicated an unacknowledged upload")
	}
	reopened := newDetailModel(client, nil)
	reopened.issue = &ytcli.Issue{IDReadable: "FILE-3"}
	reopened.issueKey = "FILE-3"
	reopened.loading = false
	reopened.mode = modeNormal
	reopened.loadPendingUploads()
	if !reopened.attachmentUnknown {
		t.Fatal("restart did not restore attachment warning")
	}
	reopened, _ = reopened.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("u")})
	if !reopened.attachmentRecoveryConfirm {
		t.Fatal("u skipped explicit reconciliation confirmation")
	}
	reopened, _ = reopened.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if !reopened.attachmentUnknown {
		t.Fatal("cancelled acknowledgement removed guard")
	}
	reopened, _ = reopened.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("u")})
	reopened, _ = reopened.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("y")})
	if reopened.attachmentUnknown {
		t.Fatal("acknowledgement did not clear guard")
	}
	completed, err = uploadSelectedFiles(client, "FILE-3", images)
	if err != nil || len(completed) != 1 || postCount.Load() != 2 {
		t.Fatalf("deliberate retry failed: %v %v %d", completed, err, postCount.Load())
	}
	_, exists, err = readAttachmentIntent(client, "FILE-3")
	if err != nil || exists {
		t.Fatal("successful upload left a stale attempt")
	}
}

func TestDefiniteAttachmentRejectionDoesNotLeaveUnknownOutcome(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "file too large", http.StatusRequestEntityTooLarge)
	}))
	defer server.Close()
	client := ytcli.NewClient()
	client.SetCredentials(server.URL, "fixture")
	_, err := uploadSelectedFiles(client, "FILE-4", []SelectedFile{{Name: "big.png", Bytes: []byte("data")}})
	if err == nil {
		t.Fatal("413 rejection was accepted")
	}
	_, exists, err := readAttachmentIntent(client, "FILE-4")
	if err != nil || exists {
		t.Fatal("definite server refusal was treated as a lost acknowledgement")
	}
}
