package ui

import (
	"github.com/joshan-kana/vela/apps/tui/config"
	"github.com/joshan-kana/vela/apps/tui/ytcli"
	"testing"
)

func TestSavedServerAuthenticatesWithoutSelector(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	client := ytcli.NewClient()
	client.SetCredentials("https://one.example.test", "fixture-secret")
	cfg := &config.Config{Servers: []config.ServerConfig{{URL: "https://one.example.test", Token: "fixture-secret"}}}
	welcome := newWelcomeModel(client, cfg, nil, "")
	if welcome.selectingServer {
		t.Fatal("known valid server still requires selection")
	}
	if !welcome.checking {
		t.Fatal("saved server was not authenticated automatically")
	}
	unknown := ytcli.NewClient()
	unknown.SetCredentials("", "")
	fallback := newWelcomeModel(unknown, cfg, nil, "")
	if !fallback.selectingServer {
		t.Fatal("no active credentials must allow choosing a saved server")
	}
}
