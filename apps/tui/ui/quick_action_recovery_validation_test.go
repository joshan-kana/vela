package ui

import (
	"reflect"
	"strings"
	"testing"

	"github.com/joshan-kana/vela/apps/tui/config"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
)

func TestRecoveryPreflightPreservesLegacyCheckpoint(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	client := ytcli.NewClient()
	client.SetCredentials("https://fixture.example.test", "fixture-token")
	for _, decision := range []string{"retry", "applied"} {
		attempt := quickActionAttempt{Version: 1, Name: "Earlier configuration", Unknown: true,
			Commands: []config.ActionCommand{
				{Type: config.ActionComment, Value: "valid first step"},
				{Type: config.ActionComment},
			}}
		if err := writeQuickAction(client, "DEMO-91", &attempt); err != nil {
			t.Fatal(err)
		}
		if err := resolveQuickAction(client, "DEMO-91", decision, attempt); err == nil || !strings.Contains(err.Error(), "invalid saved quick action") {
			t.Fatalf("%s accepted an invalid remaining command: %v", decision, err)
		}
		saved, exists, err := readQuickAction(client, "DEMO-91")
		if err != nil || !exists || !reflect.DeepEqual(saved, attempt) {
			t.Fatalf("%s changed the saved checkpoint after validation failed: %+v exists=%t err=%v", decision, saved, exists, err)
		}
		if err := resolveQuickAction(client, "DEMO-91", "discard", attempt); err != nil {
			t.Fatalf("%s left an undiscardable checkpoint: %v", decision, err)
		}
	}

	// Marking a legacy invalid last step as already applied needs no replay.
	attempt := quickActionAttempt{Version: 1, Name: "Historical", Unknown: true,
		Commands: []config.ActionCommand{{Type: config.ActionComment}}}
	if err := writeQuickAction(client, "DEMO-92", &attempt); err != nil {
		t.Fatal(err)
	}
	if err := resolveQuickAction(client, "DEMO-92", "applied", attempt); err != nil {
		t.Fatal(err)
	}
	if _, exists, err := readQuickAction(client, "DEMO-92"); err != nil || exists {
		t.Fatalf("acknowledged legacy last step could not be cleared: exists=%t err=%v", exists, err)
	}
}
