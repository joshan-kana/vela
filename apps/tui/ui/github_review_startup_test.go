package ui

import "testing"

// A direct-link launch has two phases: configure the view in NewAppModel, then
// schedule the initial requests when Bubble Tea invokes Init.
func TestGitHubDirectLinkStartsRequestsOnlyWhenTUIInitializes(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	model := NewAppModel("https://github.com/independent-org/terminal-client/pull/17")
	if model.state != stateGitHub || model.github.ref.String() != "independent-org/terminal-client#17" {
		t.Fatalf("direct GitHub link not prepared: state=%s ref=%s", model.state, model.github.ref)
	}
	if model.github.inFlight["pull"] || model.github.inFlight["user"] ||
		model.github.requestSequence["pull"] != 0 || model.github.requestSequence["user"] != 0 {
		t.Fatal("initial requests marked in flight before their commands are scheduled")
	}
	if command := model.Init(); command == nil {
		t.Fatal("Bubble Tea initialization returned no startup requests")
	}
	if !model.github.inFlight["pull"] || !model.github.inFlight["user"] ||
		model.github.requestSequence["pull"] != 1 || model.github.requestSequence["user"] != 1 {
		t.Fatalf("initial GitHub load commands suppressed by in-flight deduplication: queued=%v sequence=%v",
			model.github.inFlight, model.github.requestSequence)
	}
}
