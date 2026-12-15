package ui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

func TestActivityPagingKeepsExistingHistoryRejectsStaleAndDeduplicates(t *testing.T) {
	m := newDetailModel(nil, nil)
	m.issueKey = "EX-1"
	m.issue = &ytcli.Issue{IDReadable: "EX-1", Summary: "Issue"}
	m.width = 100
	m.height = 35
	for i := 0; i < 30; i++ {
		m.activities = append(m.activities, ytcli.ActivityItem{ID: fmt.Sprintf("id-%d", i), Timestamp: float64(100 - i)})
	}
	m.activityEpoch = 7
	m.activityCursor = "older-page"
	m.activityHasMore = true
	m.activityLoading = true
	m.activityReverse = true
	oldCount := len(m.activities)
	m, _ = m.Update(additionalActivityMsg{
		issueKey: "EX-1", epoch: 6, cursor: "older-page",
		page: ytcli.ActivityPage{Activities: []ytcli.ActivityItem{{ID: "stale"}}},
	})
	if len(m.activities) != oldCount || !m.activityLoading {
		t.Fatal("stale activity page modified active issue")
	}
	m, _ = m.Update(additionalActivityMsg{
		issueKey: "EX-1", epoch: 7, cursor: "older-page",
		page: ytcli.ActivityPage{Activities: []ytcli.ActivityItem{
			{ID: "id-29", Timestamp: float64(71)},
			{ID: "older", Timestamp: float64(70)},
		}, BeforeCursor: "before-older", HasBefore: true},
	})
	if m.activityLoading || len(m.activities) != 31 || m.activityCursor != "before-older" || !m.activityHasMore {
		t.Fatalf("activity continuation lost: count=%d cursor=%q loading=%v", len(m.activities), m.activityCursor, m.activityLoading)
	}
	if m.activities[30].ID != "older" {
		t.Fatal("activity order was not preserved")
	}
	m.activityLoading = true
	m, _ = m.Update(additionalActivityMsg{issueKey: "EX-1", epoch: 7, cursor: "before-older", err: fmt.Errorf("temporary offline")})
	if m.activityLoading || !m.activityHasMore || !strings.Contains(m.activityError, "offline") {
		t.Fatal("failed activity request lost retry state")
	}
}
