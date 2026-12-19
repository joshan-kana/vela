package ui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

func TestWorkEntryDateUsesLocalCalendarDay(t *testing.T) {
	original := time.Local
	defer func() { time.Local = original }()
	time.Local = time.FixedZone("UTC-5", -5*3600)

	t.Setenv("XDG_STATE_HOME", t.TempDir())
	var receivedDate int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/issues/EX-1/timeTracking/workItems" {
			http.NotFound(w, r)
			return
		}
		var payload struct {
			Date int64 `json:"date"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Errorf("decode work item payload: %v", err)
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		receivedDate = payload.Date
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{}`))
	}))
	defer server.Close()

	client := ytcli.NewClient()
	client.SetCredentials(server.URL, "fixture")
	m := newDetailModel(client, nil)
	m.issue = &ytcli.Issue{IDReadable: "EX-1"}
	m.issueKey = "EX-1"
	m.mode = modeTrackTime
	m.trackTypesLoaded = true
	m.trackTimeDateInput.SetValue("2026-12-14")
	m.trackTimeDurationInput.SetValue("30m")

	updated, cmd := m.updateWorkEntryMode(tea.KeyMsg{Type: tea.KeyCtrlS}, client)
	if cmd == nil {
		t.Fatalf("submission was rejected: %s", updated.trackTimeError)
	}
	msg, ok := cmd().(detailActionFinishedMsg)
	if !ok || msg.err != nil {
		t.Fatalf("work item request failed: %#v", msg)
	}
	want := time.Date(2026, 12, 14, 0, 0, 0, 0, time.Local).UnixMilli()
	if receivedDate != want {
		t.Fatalf("work item date = %d (%s), want %d (%s)", receivedDate, time.UnixMilli(receivedDate).In(time.Local), want, time.UnixMilli(want).In(time.Local))
	}
}
