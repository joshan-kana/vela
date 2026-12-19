package ytcli

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestActivityCursorPaginationUsesStableServerTokens(t *testing.T) {
	requests := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if r.URL.Path != "/api/issues/EX-4/activitiesPage" {
			t.Errorf("unexpected endpoint: %s", r.URL.Path)
		}
		query := r.URL.Query()
		if query.Get("categories") != "CommentsCategory,CustomFieldCategory" ||
			query.Get("$top") != "30" || query.Get("reverse") != "true" {
			t.Errorf("activity query is incomplete: %v", query)
		}
		if requests == 1 {
			if query.Get("cursor") != "" {
				t.Error("first request supplied cursor")
			}
			_ = json.NewEncoder(w).Encode(ActivityPage{
				Activities:   []ActivityItem{{ID: "a1", Type: "CommentActivityItem"}, {ID: "a2", Type: "CustomFieldActivityItem"}},
				BeforeCursor: "opaque@server:cursor", HasBefore: true,
			})
		} else {
			if query.Get("cursor") != "opaque@server:cursor" {
				t.Errorf("cursor was modified: %v", query)
			}
			_ = json.NewEncoder(w).Encode(ActivityPage{
				Activities: []ActivityItem{{ID: "a3", Type: "CommentActivityItem"}},
				HasBefore:  false,
			})
		}
	}))
	defer srv.Close()
	c := NewClient()
	c.SetCredentials(srv.URL, "fixture")
	categories := []string{"CommentsCategory", "CustomFieldCategory"}
	first, err := c.ListActivityPage("EX-4", categories, "", true)
	if err != nil {
		t.Fatal(err)
	}
	token, more := first.NextCursor(true)
	if !more || token != "opaque@server:cursor" {
		t.Fatalf("lost continuation token: %+v", first)
	}
	second, err := c.ListActivityPage("EX-4", categories, token, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(second.Activities) != 1 || requests != 2 {
		t.Fatalf("pagination stopped early or overfetched: %+v", second)
	}
	if _, more := second.NextCursor(true); more {
		t.Fatal("page incorrectly advertised more history")
	}
}

func TestActivityPaginationHonorsAscendingSort(t *testing.T) {
	page := ActivityPage{HasAfter: true, AfterCursor: "next-ascending"}
	if token, more := page.NextCursor(false); !more || token != "next-ascending" {
		t.Fatalf("ascending pagination used wrong direction: %q %t", token, more)
	}
	if _, more := page.NextCursor(true); more {
		t.Fatal("descending pagination used ascending cursor")
	}
}
