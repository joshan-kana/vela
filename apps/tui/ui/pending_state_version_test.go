package ui

import (
	"testing"

	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

func TestPendingAttachmentsRefuseStaleEditorsAndDeletions(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	client := ytcli.NewClient()
	client.SetCredentials("https://youtrack.test", "account")
	issue := "CASE-18"
	initial := []SelectedFile{{Name: "original.png", Bytes: []byte("original")}}
	var revision string
	if err := savePendingAttachments(client, issue, initial, &revision); err != nil {
		t.Fatal(err)
	}
	first, firstRevision, err := readPendingAttachmentsVersion(client, issue)
	if err != nil {
		t.Fatal(err)
	}
	second, secondRevision, err := readPendingAttachmentsVersion(client, issue)
	if err != nil {
		t.Fatal(err)
	}
	first = append(first, SelectedFile{Name: "later.png", Bytes: []byte("later")})
	if err := savePendingAttachments(client, issue, first, &firstRevision); err != nil {
		t.Fatal(err)
	}
	second = append(second, SelectedFile{Name: "stale.png", Bytes: []byte("stale")})
	if err := savePendingAttachments(client, issue, second, &secondRevision); err == nil {
		t.Fatal("a stale editor replaced newer pending attachments")
	}
	if err := savePendingAttachments(client, issue, nil, &secondRevision); err == nil {
		t.Fatal("a stale editor cleared newer pending attachments")
	}
	current, currentRevision, err := readPendingAttachmentsVersion(client, issue)
	if err != nil || len(current) != 2 || current[1].Name != "later.png" {
		t.Fatalf("newer attachments were lost: %+v %v", current, err)
	}
	if err := savePendingAttachments(client, issue, nil, &currentRevision); err != nil {
		t.Fatal(err)
	}
	if existing, err := readPendingAttachments(client, issue); err != nil || len(existing) != 0 {
		t.Fatalf("an acknowledged clear failed: %+v %v", existing, err)
	}
}
