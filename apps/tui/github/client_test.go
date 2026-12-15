package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
)

type stubRunner struct {
	calls  []string
	inputs [][]byte
	reply  func([]byte, []string) ([]byte, error)
}

func (s *stubRunner) Run(_ context.Context, input []byte, args ...string) ([]byte, error) {
	s.calls = append(s.calls, strings.Join(args, " "))
	s.inputs = append(s.inputs, append([]byte(nil), input...))
	if s.reply != nil {
		return s.reply(input, args)
	}
	return nil, errors.New("unexpected API request")
}
func TestParsePullReferencesNoRepositoryAssumptions(t *testing.T) {
	for _, test := range []struct{ value, want string }{
		{"https://github.com/example-org/another-client/pull/42/files#comment", "example-org/another-client#42"},
		{"Some_Project/repository.name#9", "Some_Project/repository.name#9"},
	} {
		ref, err := ParseRef(test.value)
		if err != nil || ref.String() != test.want {
			t.Fatalf("%q: %s %v", test.value, ref.String(), err)
		}
	}
	for _, input := range []string{"https://github.com.evil.test/a/b/pull/3", "https://evil.example/a/b/pull/3", "one/two#0", "one/two#-1", "a/../b#4", "a/b/c#3", "https://github.com/a/b/issues/4"} {
		if ref, err := ParseRef(input); err == nil {
			t.Errorf("accepted malformed reference: %q -> %+v", input, ref)
		}
	}
	refs := LinkedPulls("https://github.com/other-org/repository/pull/4 and https://github.com/other-org/repository/pull/4 plus https://github.com/other-org/repository/pull/7")
	if len(refs) != 2 || refs[0].Number != 4 || refs[1].Number != 7 {
		t.Fatalf("unexpected linked pulls: %+v", refs)
	}
}
func TestLinkedPullsNeverFollowsNumericPrefixOfMalformedLink(t *testing.T) {
	links := LinkedPulls("Broken https://github.com/host/project/pull/18.evil and " +
		"https://github.com/host/project/pull/23oops; " +
		"valid [review](https://github.com/another/repo/pull/24/files) " +
		"also https://github.com/another/repo/pull/25?diff=split, " +
		"incorrect https://github.com/host/project/pull/7/unknown " +
		"https://github.com/host/project/pull/37%2Fcomments")
	if len(links) != 2 || links[0].String() != "another/repo#24" || links[1].String() != "another/repo#25" {
		t.Fatalf("malformed GitHub links were followed: %+v", links)
	}
}

func TestRejectsStaleAndUnmergeablePullRequestsWithoutMutations(t *testing.T) {
	for _, tc := range []struct {
		name, sha string
		mergeable any
		draft     bool
		expect    string
	}{
		{"changed head", "new-sha", true, false, "changed"},
		{"merge conflict", "old-sha", false, false, "merge"},
		{"unknown mergeability", "old-sha", nil, false, "merge"},
		{"draft", "old-sha", true, true, "draft"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			runner := &stubRunner{reply: func(_ []byte, args []string) ([]byte, error) {
				if args[1] != "--method" || args[2] != "GET" {
					t.Fatalf("mutation unexpectedly sent: %q", args)
				}
				return json.Marshal(map[string]any{"state": "open", "head": map[string]any{"sha": tc.sha}, "mergeable": tc.mergeable, "draft": tc.draft})
			}}
			client := Client{Runner: runner}
			err := client.Merge(context.Background(), Ref{Owner: "acme", Repo: "product", Number: 17}, "old-sha", "squash")
			if err == nil || !strings.Contains(err.Error(), tc.expect) {
				t.Fatalf("expected %s, got %v", tc.expect, err)
			}
			if len(runner.calls) != 1 {
				t.Fatalf("unexpected write: %+v", runner.calls)
			}
		})
	}
}
func TestSubmitReviewKeepsVerifiedCommitAndCommentCoordinates(t *testing.T) {
	runner := &stubRunner{reply: func(input []byte, args []string) ([]byte, error) {
		if args[2] == "GET" {
			return []byte(`{"state":"open","head":{"sha":"fresh-sha"}}`), nil
		}
		if args[2] != "POST" {
			return nil, fmt.Errorf("wrong method: %q", args)
		}
		var payload struct {
			Event    string          `json:"event"`
			CommitID string          `json:"commit_id"`
			Comments []InlineComment `json:"comments"`
		}
		if err := json.Unmarshal(input, &payload); err != nil {
			t.Fatal(err)
		}
		if payload.Event != "COMMENT" || payload.CommitID != "fresh-sha" || len(payload.Comments) != 1 || payload.Comments[0].Path != "src/code.go" || payload.Comments[0].Line != 25 || payload.Comments[0].Side != "RIGHT" {
			t.Fatalf("inline review corrupted: %+v", payload)
		}
		return []byte(`{"id":109,"state":"COMMENTED"}`), nil
	}}
	client := Client{Runner: runner}
	err := client.SubmitReview(context.Background(), Ref{Owner: "any", Repo: "any", Number: 8}, "fresh-sha", "COMMENT", "notes", []InlineComment{{Path: "src/code.go", Line: 25, Side: "RIGHT", Body: "A useful observation"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(runner.calls) != 2 || !strings.Contains(runner.calls[1], "--input -") {
		t.Fatalf("request not submitted as structured JSON: %+v", runner.calls)
	}
}
func TestRejectsInvalidDiffCommentsBeforeNetworkAccess(t *testing.T) {
	runner := &stubRunner{}
	client := Client{Runner: runner}
	err := client.SubmitReview(context.Background(), Ref{Owner: "a", Repo: "b", Number: 1}, "head", "COMMENT", "", []InlineComment{{Path: "a.go", Line: 0, Side: "RIGHT", Body: "invalid"}})
	if err == nil || len(runner.calls) != 0 {
		t.Fatalf("invalid comment reached network: %v, %v", err, runner.calls)
	}
}
