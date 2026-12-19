package github

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestClassicCommitStatusesDeduplicateAndUseLatestState(t *testing.T) {
	runner := &stubRunner{reply: func(_ []byte, args []string) ([]byte, error) {
		if len(args) < 4 || !strings.Contains(args[3], "/commits/headsha/statuses") {
			return nil, fmt.Errorf("unexpected GitHub endpoint: %v", args)
		}
		records := []map[string]string{
			{"context": "deployment", "state": "pending", "target_url": "https://example.invalid/run/new"},
			{"context": "deployment", "state": "success", "target_url": "https://example.invalid/run/old"},
			{"context": "lint", "state": "success", "target_url": "https://example.invalid/lint"},
		}
		return json.Marshal(records)
	}}
	checks, err := (&Client{Runner: runner}).Statuses(context.Background(), Ref{Owner: "any", Repo: "client", Number: 12}, "headsha")
	if err != nil || len(checks) != 2 {
		t.Fatalf("lost separate commit status checks: %+v, %v", checks, err)
	}
	if checks[0].Name != "deployment (commit status)" || checks[0].Status != "in_progress" || checks[0].Conclusion != "" || checks[0].HTMLURL != "https://example.invalid/run/new" {
		t.Fatalf("did not preserve latest pending deployment status: %+v", checks[0])
	}
	if checks[1].Conclusion != "success" {
		t.Fatalf("lost successful lint status: %+v", checks[1])
	}
}
