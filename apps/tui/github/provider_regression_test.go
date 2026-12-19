package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestGitHubChecksConsumeEveryReportedPage(t *testing.T) {
	first := make([]Check, 100)
	for i := range first {
		first[i] = Check{Name: fmt.Sprintf("job-%d", i)}
	}
	pages := 0
	runner := &stubRunner{reply: func(_ []byte, args []string) ([]byte, error) {
		pages++
		if strings.HasSuffix(args[3], "&page=1") {
			return json.Marshal(map[string]any{"total_count": 101, "check_runs": first})
		}
		if strings.HasSuffix(args[3], "&page=2") {
			return []byte(`{"total_count":101,"check_runs":[{"name":"job-100"}]}`), nil
		}
		return nil, errors.New("unexpected check page")
	}}
	client := Client{Runner: runner}
	items, err := client.Checks(context.Background(), Ref{Owner: "some-org", Repo: "some-repo", Number: 10}, "head-sha")
	if err != nil || len(items) != 101 || items[100].Name != "job-100" || pages != 2 {
		t.Fatalf("checks missing later page: %d items, %d requests, err=%v", len(items), pages, err)
	}
}

func TestGitHubReviewThreadCommentPagination(t *testing.T) {
	calls := 0
	runner := &stubRunner{reply: func(input []byte, args []string) ([]byte, error) {
		calls++
		var req struct {
			Query     string `json:"query"`
			Variables struct {
				Cursor string `json:"cursor"`
			} `json:"variables"`
		}
		if err := json.Unmarshal(input, &req); err != nil {
			t.Fatal(err)
		}
		if calls == 1 {
			if req.Variables.Cursor != "" {
				t.Fatal("unexpected initial review cursor")
			}
			return []byte(`{"data":{"repository":{"pullRequest":{"reviewThreads":{"nodes":[{"id":"thread-1","path":"code.go","comments":{"nodes":[{"id":"c-1","body":"first"}],"pageInfo":{"hasNextPage":true,"endCursor":"comment-after"}}}],"pageInfo":{"hasNextPage":false}}}}}}`), nil
		}
		if calls == 2 {
			if req.Variables.Cursor != "comment-after" || !strings.Contains(req.Query, "PullRequestReviewThread") {
				t.Fatalf("wrong thread pagination query: %+v", req)
			}
			return []byte(`{"data":{"node":{"comments":{"nodes":[{"id":"c-2","body":"second"}],"pageInfo":{"hasNextPage":false,"endCursor":""}}}}}`), nil
		}
		return nil, errors.New("unexpected comment page")
	}}
	client := Client{Runner: runner}
	threads, err := client.Threads(context.Background(), Ref{Owner: "any", Repo: "repo", Number: 4})
	if err != nil || len(threads) != 1 || len(threads[0].Comments.Nodes) != 2 || threads[0].Comments.Nodes[1].ID != "c-2" || calls != 2 {
		t.Fatalf("thread conversation truncated: %+v err=%v calls=%d", threads, err, calls)
	}
}

func TestGitHubMutationAcknowledgements(t *testing.T) {
	ref := Ref{Owner: "acme", Repo: "client", Number: 31}
	t.Run("review", func(t *testing.T) {
		for _, response := range []struct {
			raw     string
			success bool
		}{
			{`{"id":501,"state":"APPROVED"}`, true},
			{`{"id":501,"state":"COMMENTED"}`, false},
			{`{"state":"APPROVED"}`, false},
			{`{}`, false},
		} {
			runner := &stubRunner{reply: func(_ []byte, args []string) ([]byte, error) {
				if args[2] == "GET" {
					return []byte(`{"state":"open","head":{"sha":"hash"}}`), nil
				}
				return []byte(response.raw), nil
			}}
			client := Client{Runner: runner}
			err := client.SubmitReview(context.Background(), ref, "hash", "APPROVE", "looks good", nil)
			if (err == nil) != response.success {
				t.Errorf("review %s: unexpected error %v", response.raw, err)
			}
		}
	})
	t.Run("thread resolution", func(t *testing.T) {
		for _, response := range []struct {
			raw     string
			success bool
		}{
			{`{"data":{"resolveReviewThread":{"thread":{"id":"THREAD1","isResolved":true}}}}`, true},
			{`{"data":{"resolveReviewThread":{"thread":{"id":"OTHER","isResolved":true}}}}`, false},
			{`{"data":{"resolveReviewThread":{"thread":{"id":"THREAD1","isResolved":false}}}}`, false},
			{`{"data":{}}`, false},
		} {
			runner := &stubRunner{reply: func(_ []byte, _ []string) ([]byte, error) { return []byte(response.raw), nil }}
			client := Client{Runner: runner}
			err := client.ResolveThread(context.Background(), "THREAD1", true)
			if (err == nil) != response.success {
				t.Errorf("thread %s: unexpected error %v", response.raw, err)
			}
		}
	})
	t.Run("draft", func(t *testing.T) {
		for _, response := range []struct {
			raw     string
			success bool
		}{
			{`{"data":{"convertPullRequestToDraft":{"pullRequest":{"id":"NODE1","isDraft":true}}}}`, true},
			{`{"data":{"convertPullRequestToDraft":{"pullRequest":{"id":"NODE1","isDraft":false}}}}`, false},
			{`{"data":{}}`, false},
		} {
			runner := &stubRunner{reply: func(_ []byte, args []string) ([]byte, error) {
				if args[2] == "GET" {
					return []byte(`{"state":"open","head":{"sha":"hash"},"node_id":"NODE1","draft":false}`), nil
				}
				return []byte(response.raw), nil
			}}
			client := Client{Runner: runner}
			err := client.SetDraft(context.Background(), ref, "hash", true)
			if (err == nil) != response.success {
				t.Errorf("draft %s: unexpected error %v", response.raw, err)
			}
		}
	})
	t.Run("merge", func(t *testing.T) {
		for _, response := range []struct {
			raw     string
			success bool
		}{
			{`{"merged":true,"sha":"new-head"}`, true},
			{`{"merged":false}`, false},
			{`{}`, false},
		} {
			runner := &stubRunner{reply: func(_ []byte, args []string) ([]byte, error) {
				if args[2] == "GET" {
					return []byte(`{"state":"open","head":{"sha":"hash"},"mergeable":true,"mergeable_state":"clean"}`), nil
				}
				return []byte(response.raw), nil
			}}
			client := Client{Runner: runner}
			err := client.Merge(context.Background(), ref, "hash", "squash")
			if (err == nil) != response.success {
				t.Errorf("merge %s: unexpected error %v", response.raw, err)
			}
		}
	})
	t.Run("thread reply", func(t *testing.T) {
		for _, response := range []struct {
			raw     string
			success bool
		}{
			{`{"id":501,"in_reply_to_id":20}`, true},
			{`{"id":501,"in_reply_to_id":21}`, false},
			{`{"id":0}`, false},
		} {
			runner := &stubRunner{reply: func(_ []byte, _ []string) ([]byte, error) { return []byte(response.raw), nil }}
			client := Client{Runner: runner}
			err := client.Reply(context.Background(), ref, 20, "discussion")
			if (err == nil) != response.success {
				t.Errorf("reply %s: unexpected error %v", response.raw, err)
			}
		}
	})
}

func TestReviewBodyRequirementsMatchGitHubContract(t *testing.T) {
	client := Client{Runner: &stubRunner{}}
	ref := Ref{Owner: "independent-org", Repo: "example", Number: 42}
	for _, event := range []string{"COMMENT", "REQUEST_CHANGES"} {
		err := client.SubmitReview(context.Background(), ref, "sha", event, " ", []InlineComment{
			{Path: "src/example.go", Line: 10, Side: "RIGHT", Body: "Specific inline explanation"},
		})
		if err == nil || !strings.Contains(err.Error(), "summary") {
			t.Fatalf("%s must require a review summary even with inline comments: %v", event, err)
		}
	}
}

func TestThreadsQueryIncludesViewerResolutionPermissions(t *testing.T) {
	runner := &stubRunner{reply: func(input []byte, _ []string) ([]byte, error) {
		var payload struct {
			Query string `json:"query"`
		}
		if err := json.Unmarshal(input, &payload); err != nil {
			return nil, err
		}
		if !strings.Contains(payload.Query, "viewerCanResolve") || !strings.Contains(payload.Query, "viewerCanUnresolve") {
			return nil, errors.New("review thread query omits current viewer permissions")
		}
		return []byte(`{"data":{"repository":{"pullRequest":{"reviewThreads":{"nodes":[{"id":"thread","isResolved":false,"viewerCanResolve":true,"viewerCanUnresolve":false,"comments":{"nodes":[],"pageInfo":{"hasNextPage":false}}}],"pageInfo":{"hasNextPage":false}}}}}}`), nil
	}}
	threads, err := (&Client{Runner: runner}).Threads(context.Background(), Ref{Owner: "another", Repo: "code", Number: 7})
	if err != nil || len(threads) != 1 || !threads[0].ViewerCanResolve || threads[0].ViewerCanUnresolve {
		t.Fatalf("permissions unavailable or misinterpreted: %+v %v", threads, err)
	}
}
