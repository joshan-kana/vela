package ui

import (
	"errors"
	"fmt"
	"strings"

	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

// A work entry is non-idempotent. Save an unresolved intent before attempting
// the HTTP write so losing the acknowledgement, or the client process, cannot
// silently turn a repeated submission into duplicate recorded work.
type workIntent struct {
	AttemptID string `json:"attempt_id,omitempty"`
	Version   int    `json:"version"`
	DateMs    int64  `json:"date_ms"`
	Minutes   int    `json:"minutes"`
	TypeID    string `json:"type_id"`
	Comment   string `json:"comment"`
}

func persistWorkIntent(client *ytcli.Client, issue string, intent workIntent, idOut ...*string) error {
	if client == nil || client.AccountStorageKey() == "" || issue == "" {
		return errors.New("cannot safely identify the account for work entry recovery")
	}
	intent.Version = 1
	if intent.AttemptID == "" {
		id, err := newWriteID()
		if err != nil {
			return err
		}
		intent.AttemptID = id
	}
	if err := saveDraftOnlyIfAbsent(client.AccountStorageKey(), "work-entry", issue, intent); err != nil {
		return err
	}
	if len(idOut) > 0 && idOut[0] != nil {
		*idOut[0] = intent.AttemptID
	}
	return nil
}

func readWorkIntent(client *ytcli.Client, issue string) (workIntent, bool, error) {
	if client == nil || client.AccountStorageKey() == "" || issue == "" {
		return workIntent{}, false, errors.New("work entry recovery is unavailable without an account and issue")
	}
	var intent workIntent
	exists, err := loadDraft(client.AccountStorageKey(), "work-entry", issue, &intent)
	if err != nil {
		return intent, false, err
	}
	if exists && intent.Version != 1 {
		return intent, true, fmt.Errorf("unsupported work entry recovery version %d", intent.Version)
	}
	return intent, exists, nil
}

func clearWorkIntent(client *ytcli.Client, issue string, expectedIDs ...string) error {
	if client == nil || client.AccountStorageKey() == "" || issue == "" {
		return errors.New("cannot identify the account for work entry recovery")
	}
	expected := ""
	if len(expectedIDs) > 0 {
		expected = expectedIDs[0]
	}
	return deleteDraftMatchingAttempt(client.AccountStorageKey(), "work-entry", issue, expected)
}

func (m *detailModel) loadWorkIntent() {
	m.workIntentUnknown = false
	m.workIntentError = ""
	m.workIntentID = ""
	if m.client == nil || m.client.AccountStorageKey() == "" || m.issueKey == "" {
		return
	}
	intent, exists, err := readWorkIntent(m.client, m.issueKey)
	if err != nil {
		m.workIntentUnknown = true
		m.workIntentError = err.Error()
		return
	}
	if exists {
		m.workIntentID = intent.AttemptID
		m.workIntentUnknown = true
		m.workIntentError = fmt.Sprintf("Unconfirmed %dm work entry from %s. Verify the issue's work log, then u to acknowledge.",
			intent.Minutes, strings.TrimSpace(intent.Comment))
	}
}
