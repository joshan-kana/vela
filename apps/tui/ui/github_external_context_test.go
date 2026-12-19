package ui

import (
	"errors"
	"strings"
	"testing"

	"github.com/joshan-kana/vela/apps/tui/github"
)

func TestExternalGithubCompletionDoesNotChangeAnotherPullRequest(t *testing.T) {
	m := newGithubModel()
	if !m.prepare("independent/first#2") {
		t.Fatal("first PR was not accepted")
	}
	stale := githubExternalResultMsg{generation: m.generation, ref: m.ref, err: errors.New("first check failed")}
	if !m.prepare("independent/second#3") {
		t.Fatal("second PR was not accepted")
	}
	m.pull = &github.Pull{State: "open", Head: github.Head{SHA: "second"}}
	next, _ := m.update(stale)
	if next.err != nil || next.status != "" {
		t.Fatalf("stale browser completion leaked: %v, %q", next.err, next.status)
	}

	current := githubExternalResultMsg{generation: next.generation, ref: next.ref, err: errors.New("current check failed")}
	next, _ = next.update(current)
	if next.err == nil || !strings.Contains(next.err.Error(), "current check failed") {
		t.Fatalf("current PR browser failure was lost: %v", next.err)
	}
}

func TestGitHubSignInCompletionCannotRefreshAnotherPullRequest(t *testing.T) {
	m := newGithubModel()
	if !m.prepare("independent/first#2") {
		t.Fatal("first PR not accepted")
	}
	stale := githubLoginResultMsg{generation: m.generation, ref: m.ref}
	if !m.prepare("independent/second#3") {
		t.Fatal("second PR not accepted")
	}
	next, cmd := m.update(stale)
	if cmd != nil || next.loading != "pull" || next.status != "" {
		t.Fatalf("late login replaced another PR's load: loading=%q status=%q", next.loading, next.status)
	}
}
