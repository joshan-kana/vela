package ui

import (
	"fmt"
	tea "github.com/charmbracelet/bubbletea"
	"testing"
)

func TestPartialCreationCannotCreateDuplicateIssue(t *testing.T) {
	m := newFormModel(nil, nil)
	m.width = 100
	m.height = 30
	m, _ = m.Update(formSubmittedMsg{issueID: "SAMPLE-8", baseSaved: true, err: fmt.Errorf("attachment failed")})
	if m.completedIssueID != "SAMPLE-8" || !m.errPopupShow {
		t.Fatal("saved issue not tracked after follow-up error")
	}
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m, cmd := m.Update(tea.KeyMsg{Type: tea.KeyCtrlS})
	if cmd == nil {
		t.Fatal("expected navigation to already-created issue")
	}
	result, ok := cmd().(formContinueToIssueMsg)
	if !ok || result.issueID != "SAMPLE-8" {
		t.Fatalf("submission retried original write rather than continuing: %#v", result)
	}
}

func TestFailedBaseMutationNeverClaimsSuccess(t *testing.T) {
	m := newFormModel(nil, nil)
	m, _ = m.Update(formSubmittedMsg{issueID: "SAMPLE-8", err: fmt.Errorf("write failed")})
	if m.completedIssueID != "" {
		t.Fatal("failed base write claimed saved issue")
	}
}
