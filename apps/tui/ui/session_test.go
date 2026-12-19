package ui

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSessionRestoresOnlySupportedRouteForMatchingServer(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	session := sessionLocation{Version: 1, Server: "https://one.example.test", Screen: stateDetail, Data: "ACME-7", HomeSection: 1}
	if err := writeSession(session); err != nil {
		t.Fatal(err)
	}
	restored := readSession("https://one.example.test/")
	if restored == nil || restored.Screen != stateDetail || restored.Data != "ACME-7" || restored.HomeSection != 1 {
		t.Fatalf("lost saved session: %+v", restored)
	}
	if wrong := readSession("https://other.example.test"); wrong != nil {
		t.Fatal("restored route from unrelated server")
	}
	path, err := serverSessionPath("https://one.example.test")
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("state file has permissions %o", info.Mode().Perm())
	}
	directory, err := os.Stat(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	if directory.Mode().Perm() != 0700 {
		t.Fatalf("state dir has permissions %o", directory.Mode().Perm())
	}
}

func TestSessionsRemainIndependentBetweenServers(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	a := sessionLocation{Version: 1, Server: "https://example-a.test", Screen: stateDetail, Data: "DEMO-2"}
	b := sessionLocation{Version: 1, Server: "https://example-b.test", Screen: stateIssues, Data: "DEMO"}
	for _, session := range []sessionLocation{a, b} {
		if err := writeSession(session); err != nil {
			t.Fatal(err)
		}
	}
	first, second := readSession(a.Server), readSession(b.Server)
	if first == nil || first.Data != a.Data || second == nil || second.Data != b.Data {
		t.Fatalf("server sessions overwritten: %v %v", first, second)
	}
}
