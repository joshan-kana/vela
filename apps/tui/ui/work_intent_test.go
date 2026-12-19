package ui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

func TestWorkEntryLostAcknowledgementCannotBeRepeatedWithoutReconciliation(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/issues/EX-7/timeTracking/workItems" {
			t.Errorf("wrong request %s %s", r.Method, r.URL.Path)
			http.Error(w, "wrong route", 404)
			return
		}
		if requests.Add(1) == 1 {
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
	defer srv.Close()
	client := ytcli.NewClient()
	client.SetCredentials(srv.URL, "test-identity")
	m := newDetailModel(client, nil)
	m.issue = &ytcli.Issue{IDReadable: "EX-7"}
	m.issueKey = "EX-7"
	m.loading = false
	m.trackTypesLoaded = true
	m.mode = modeTrackTime
	m.trackTimeDateInput.SetValue("2026-12-13")
	m.trackTimeDurationInput.SetValue("45m")
	m.trackTimeCommentInput.SetValue("Audit work")
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyCtrlS})
	if cmd == nil {
		t.Fatal("first valid submission was not started")
	}
	if requests.Load() != 0 {
		t.Fatal("network write occurred before the async command")
	}
	intent, exists, err := readWorkIntent(client, "EX-7")
	if err != nil || !exists || intent.Minutes != 45 {
		t.Fatalf("write intent not durable before POST: %+v %v %v", intent, exists, err)
	}
	next, _ = next.Update(cmd())
	if !next.workIntentUnknown || requests.Load() != 1 {
		t.Fatal("lost server acknowledgement was not blocked")
	}
	next, cmd = next.Update(tea.KeyMsg{Type: tea.KeyCtrlS})
	if cmd != nil || requests.Load() != 1 {
		t.Fatal("unconfirmed work entry was sent twice")
	}
	reopened := newDetailModel(client, nil)
	reopened.issue = &ytcli.Issue{IDReadable: "EX-7"}
	reopened.issueKey = "EX-7"
	reopened.trackTypesLoaded = true
	reopened.loading = false
	reopened, _ = reopened.performNormalAction("detail.work")
	if !reopened.workIntentUnknown || !strings.Contains(reopened.trackTimeError, "Unconfirmed") {
		t.Fatalf("restarted editor lost pending outcome: %+v", reopened.workIntentError)
	}
	reopened, cmd = reopened.Update(tea.KeyMsg{Type: tea.KeyCtrlS})
	if cmd != nil || requests.Load() != 1 {
		t.Fatal("restarting bypassed duplicate guard")
	}
	reopened, _ = reopened.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("u")})
	if !reopened.workRecoveryConfirm {
		t.Fatal("acknowledgement did not request explicit confirmation")
	}
	reopened, _ = reopened.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if !reopened.workIntentUnknown {
		t.Fatal("cancelled acknowledgement removed guard")
	}
	reopened, _ = reopened.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("u")})
	reopened, _ = reopened.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("y")})
	if reopened.workIntentUnknown {
		t.Fatal("explicit acknowledgement did not unblock")
	}
	_, exists, err = readWorkIntent(client, "EX-7")
	if err != nil || exists {
		t.Fatal("recovered write intent survived explicit acknowledgement")
	}
	reopened.trackTimeDateInput.SetValue("2026-12-13")
	reopened.trackTimeDurationInput.SetValue("45m")
	reopened, cmd = reopened.Update(tea.KeyMsg{Type: tea.KeyCtrlS})
	if cmd == nil {
		t.Fatal("deliberate resubmission remained blocked")
	}
	reopened, _ = reopened.Update(cmd())
	if reopened.workIntentUnknown || requests.Load() != 2 {
		t.Fatal("acknowledged work submission failed")
	}
	_, exists, err = readWorkIntent(client, "EX-7")
	if err != nil || exists {
		t.Fatal("successful acknowledged write left recovery marker")
	}
}

func TestDefinitelyRejectedWorkEntryClearsGuard(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "forbidden", http.StatusForbidden)
	}))
	defer srv.Close()
	client := ytcli.NewClient()
	client.SetCredentials(srv.URL, "fixture")
	m := newDetailModel(client, nil)
	m.issue = &ytcli.Issue{IDReadable: "EX-4"}
	m.issueKey = "EX-4"
	m.mode = modeTrackTime
	m.loading = false
	m.trackTypesLoaded = true
	m.trackTimeDateInput.SetValue("2026-12-13")
	m.trackTimeDurationInput.SetValue("1h")
	m, cmd := m.Update(tea.KeyMsg{Type: tea.KeyCtrlS})
	if cmd == nil {
		t.Fatal("submission did not start")
	}
	m, _ = m.Update(cmd())
	if m.workIntentUnknown {
		t.Fatal("definite 403 refusal unnecessarily locked another work entry")
	}
}
