package github

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type accountSwapRunner struct {
	active     string
	writeActor string
}

func (r *accountSwapRunner) Run(ctx context.Context, _ []byte, args ...string) ([]byte, error) {
	if len(args) >= 2 && args[0] == "auth" && args[1] == "token" {
		return []byte("fixture-alice-token\n"), nil
	}
	if len(args) < 4 || args[0] != "api" {
		return nil, fmt.Errorf("unexpected gh call: %v", args)
	}
	actor := r.active
	if token, ok := ctx.Value(pinnedTokenKey{}).(string); ok && token == "fixture-alice-token" {
		actor = "alice"
	}
	switch args[3] {
	case "user":
		return []byte(fmt.Sprintf(`{"login":%q}`, actor)), nil
	case "repos/demo/project/pulls/2":
		r.active = "bob" // unrelated `gh auth switch` after the identity preflight
		return []byte(`{"head":{"sha":"abc"},"state":"open"}`), nil
	case "repos/demo/project/pulls/2/reviews":
		r.writeActor = actor
		return []byte(`{"id":77,"state":"COMMENTED"}`), nil
	default:
		return nil, fmt.Errorf("unexpected endpoint: %q", args[3])
	}
}

func TestPinnedWriteKeepsTheVerifiedAccountAcrossIndependentGithubCalls(t *testing.T) {
	runner := &accountSwapRunner{active: "alice"}
	client := Client{Runner: runner}
	pinned, err := client.PinAuthentication(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	user, err := pinned.WhoAmI(context.Background())
	if err != nil || user.Login != "alice" {
		t.Fatalf("wrong pinned account: %+v %v", user, err)
	}
	err = pinned.SubmitReview(context.Background(), Ref{Owner: "demo", Repo: "project", Number: 2}, "abc", "COMMENT", "Reviewed", nil)
	if err != nil {
		t.Fatal(err)
	}
	if runner.active != "bob" || runner.writeActor != "alice" {
		t.Fatalf("review was sent as %q after current account switched to %q", runner.writeActor, runner.active)
	}
}

func TestAuthenticationPinRejectsEmptyOrUnusableCredentialsBeforeWriting(t *testing.T) {
	for _, response := range []string{"", "not one token\n"} {
		runner := &stubRunner{reply: func(_ []byte, args []string) ([]byte, error) {
			if len(args) < 2 || args[0] != "auth" {
				return nil, errors.New("API write was attempted before credentials were pinned")
			}
			return []byte(response), nil
		}}
		client := Client{Runner: runner}
		if _, err := client.PinAuthentication(context.Background()); err == nil {
			t.Fatalf("accepted unusable GitHub token %q", response)
		}
		if len(runner.calls) != 1 || !strings.HasPrefix(runner.calls[0], "auth token ") {
			t.Fatalf("unexpected calls: %+v", runner.calls)
		}
	}
}

func TestCliRunnerPinsTokenInEnvironmentWithoutChangingOtherCommands(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "gh")
	if err := os.WriteFile(path, []byte("#!/bin/sh\nprintf %s \"${GH_TOKEN-}\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("GH_TOKEN", "ambient-fixture")
	runner := commandRunner{}
	ctx := context.WithValue(context.Background(), pinnedTokenKey{}, "pinned-fixture")
	pinned, err := runner.Run(ctx, nil, "api", "user")
	if err != nil || string(pinned) != "pinned-fixture" {
		t.Fatalf("pinned command used wrong credential: %v %q", err, pinned)
	}
	ordinary, err := runner.Run(context.Background(), nil, "api", "user")
	if err != nil || string(ordinary) != "ambient-fixture" {
		t.Fatalf("credential leaked to subsequent command: %v %q", err, ordinary)
	}
}
