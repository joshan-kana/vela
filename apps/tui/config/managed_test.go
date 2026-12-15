package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeManaged(t *testing.T, data string) {
	t.Helper()
	path, err := ManagedPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestDeclarativeSettingsOverrideOnlySelectedTopLevelPreferences(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	original, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	original.Token = "private-credential"
	original.PageSize = 17
	original.Keybindings = map[string][]string{"detail.comment": {"z"}}
	if err := SaveConfig(original); err != nil {
		t.Fatal(err)
	}
	writeManaged(t, `{"page_size":30,"theme":"terminal","keybindings":{"detail.comment":["x"]}}`)
	cfg, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.PageSize != 30 || cfg.Token != "private-credential" || cfg.Keybindings["detail.comment"][0] != "x" {
		t.Fatalf("wrong declarative precedence: page=%d, token-present=%v, keys=%v", cfg.PageSize, cfg.Token != "", cfg.Keybindings)
	}
	cfg.SortDirection = "desc"
	if err := SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	path, err := ConfigPath()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var local struct {
		PageSize      int                 `json:"page_size"`
		Token         string              `json:"token"`
		SortDirection string              `json:"sort_direction"`
		Keybindings   map[string][]string `json:"keybindings"`
	}
	if err := json.Unmarshal(raw, &local); err != nil {
		t.Fatal(err)
	}
	if local.PageSize != 17 || local.Token != "private-credential" || local.SortDirection != "desc" || local.Keybindings["detail.comment"][0] != "z" {
		t.Fatal("saving an unrelated preference overwrote local settings or credentials")
	}
	cfg.PageSize = 42
	if err := SaveConfig(cfg); err == nil || !strings.Contains(err.Error(), "managed declaratively") {
		t.Fatalf("managed field was writable: %v", err)
	}
}

func TestManagedSettingsRejectSecretsAndInvalidTypes(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	for _, contents := range []string{
		"",
		`{"token":"must-not-enter-nix-store"}`,
		`{"page_size":"thirty"}`,
		`{"page_size":null}`,
		`{"page_size":0}`,
		`{"actions":{"EX":[{"name":"Missing shortcut"}]}}`,
		`{"actions":{"TEST":[{"name":"n","shortcut":"a","commands":[{"type":"field","unknown":"x"}]}]}}`,
		`[]`,
	} {
		writeManaged(t, contents)
		if _, err := LoadConfig(); err == nil {
			t.Fatalf("invalid managed settings accepted: %s", contents)
		}
	}
}

func TestManagedKeybindingsTakePrecedenceInLiveReload(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	cfg.Keybindings = map[string][]string{
		"detail.comment":     {"z"},
		"dashboard.projects": {"b"},
	}
	if err := SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	writeManaged(t, `{"keybindings":{"detail.comment":["x"]}}`)
	keys, err := ReadKeybindings()
	if err != nil || keys["detail.comment"][0] != "x" {
		t.Fatalf("managed remap was not applied: %v, %v", keys, err)
	}
	if _, hasLocal := keys["dashboard.projects"]; hasLocal {
		t.Fatal("the live reload merged local bindings that the declarative map replaces")
	}
	writeManaged(t, `{"keybindings":{"detail.comment":["c"]}}`)
	keys, err = ReadKeybindings()
	if err != nil || keys["detail.comment"][0] != "c" {
		t.Fatalf("managed remap was not reloaded: %v, %v", keys, err)
	}
}

func TestUpdatedDeclarativeBindingsDoNotBlockOtherPreferenceSaves(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	writeManaged(t, `{"keybindings":{"detail.comment":["x"]}}`)
	cfg, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	writeManaged(t, `{"keybindings":{"detail.comment":["z"]}}`)
	if err := cfg.AdoptReloadedKeybindings(map[string][]string{"detail.comment": {"z"}}); err != nil {
		t.Fatal(err)
	}
	cfg.SortColumn = "Priority"
	if err := SaveConfig(cfg); err != nil {
		t.Fatalf("unrelated preference failed after Nix switch: %v", err)
	}
	writeManaged(t, `{}`)
	if err := cfg.AdoptReloadedKeybindings(nil); err != nil {
		t.Fatal(err)
	}
	cfg.SortColumn = "ID"
	if err := SaveConfig(cfg); err != nil {
		t.Fatalf("unrelated preference failed after managed setting removal: %v", err)
	}
}
