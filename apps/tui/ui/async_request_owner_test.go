package ui

import (
	"github.com/joshan-kana/vela/apps/tui/config"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
	"testing"
)

func TestExternalCompletionCannotChangeAnotherIssueOrVisit(t *testing.T) {
	for _, tc := range []struct {
		name    string
		message any
	}{
		{"browser", browserFinishedMsg{request: detailRequest{key: "ONE-1", version: 1}}},
		{"popup", popupFinishedMsg{request: detailRequest{key: "ONE-1", version: 1}}},
		{"attachment", openFileFinishedMsg{request: detailRequest{key: "ONE-1", version: 1}, fileName: "file.png"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := newDetailModel(nil, &config.Config{})
			m.issueKey = "TWO-1"
			m.requestVersion = 2
			m.issue = &ytcli.Issue{IDReadable: "TWO-1"}
			m.loading = true
			next, _ := m.Update(tc.message)
			if !next.loading || next.statusMessage != "" {
				t.Errorf("stale result modified active issue: loading=%t status=%q", next.loading, next.statusMessage)
			}
			m.issueKey = "ONE-1"
			next, _ = m.Update(tc.message)
			if !next.loading || next.statusMessage != "" {
				t.Errorf("stale result for earlier visit modified same issue: loading=%t status=%q", next.loading, next.statusMessage)
			}
		})
	}
}
