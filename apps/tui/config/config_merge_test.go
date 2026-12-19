package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestSortingPreservesExternalBindingsAndUnrelatedSettings(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg, err := LoadConfig()
	if err != nil {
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
	var values map[string]any
	if err := json.Unmarshal(raw, &values); err != nil {
		t.Fatal(err)
	}
	values["keybindings"] = map[string]any{"navigation.down": []string{"ctrl+e"}}
	values["external_preference"] = map[string]any{"preserve": "yes"}
	updated, err := json.Marshal(values)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, updated, 0600); err != nil {
		t.Fatal(err)
	}
	cfg.SortDirection = "desc"
	if err := SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	saved, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(saved, &values); err != nil {
		t.Fatal(err)
	}
	keys := values["keybindings"].(map[string]any)["navigation.down"].([]any)
	if keys[0] != "ctrl+e" || values["sort_direction"] != "desc" {
		t.Fatalf("saving sort erased an external preference: %s", saved)
	}
	if values["external_preference"].(map[string]any)["preserve"] != "yes" {
		t.Fatalf("unknown external preference erased: %s", saved)
	}
	cfg.SortDirection = "asc"
	if err := SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	secondSave, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(secondSave, &values); err != nil {
		t.Fatal(err)
	}
	if values["external_preference"].(map[string]any)["preserve"] != "yes" {
		t.Fatalf("second preference save erased an unsupported extension: %s", secondSave)
	}
}

func TestConflictingSettingsFromTwoWindowsAreNotOverwritten(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	first, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	second, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	first.SortColumn = "ID"
	if err := SaveConfig(first); err != nil {
		t.Fatal(err)
	}
	second.SortColumn = "Priority"
	if err := SaveConfig(second); err == nil {
		t.Fatal("second window overwrote a newer sort preference")
	}
	restored, err := LoadConfig()
	if err != nil || restored.SortColumn != "ID" {
		t.Fatalf("first preference was lost: %+v %v", restored, err)
	}
}

func TestIdenticalExternalEditsDoNotTriggerFalseConflict(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	first, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	second, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	first.SortColumn = "Priority"
	second.SortColumn = "Priority"
	if err := SaveConfig(first); err != nil {
		t.Fatal(err)
	}
	if err := SaveConfig(second); err != nil {
		t.Fatalf("identical accepted preference was rejected: %v", err)
	}
}

func TestLoadingSparseSettingsPreservesUnknownFieldsThroughNormalization(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	path, err := ConfigPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	original := []byte("{\"url\":\"https://example.test\",\"custom_extension\":{\"mode\":\"keep\",\"nested\":{\"x\":42}}}")
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.PageSize <= 0 {
		t.Fatal("defaults were not applied")
	}
	for step := 0; step < 3; step++ {
		if step == 1 {
			cfg.SortDirection = "desc"
			if err := SaveConfig(cfg); err != nil {
				t.Fatal(err)
			}
		}
		if step == 2 {
			cfg, err = LoadConfig()
			if err != nil {
				t.Fatal(err)
			}
		}
		saved, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var result map[string]json.RawMessage
		if err := json.Unmarshal(saved, &result); err != nil {
			t.Fatal(err)
		}
		var extension map[string]any
		if err := json.Unmarshal(result["custom_extension"], &extension); err != nil {
			t.Fatalf("step %d deleted extension: %v\n%s", step, err, saved)
		}
		nested, ok := extension["nested"].(map[string]any)
		if !ok || extension["mode"] != "keep" || nested["x"] != float64(42) {
			t.Fatalf("step %d modified extension: %s", step, saved)
		}
	}
}

func TestExternalKeybindingsArePreservedWithoutSilentRuntimeAdoption(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	cfg.Keybindings = map[string][]string{"detail.comment": {"x"}}
	if err := SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	path, err := ConfigPath()
	if err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var values map[string]json.RawMessage
	if err := json.Unmarshal(content, &values); err != nil {
		t.Fatal(err)
	}
	values["keybindings"] = json.RawMessage("{\"navigation.down\":[\"esc\"],\"navigation.back\":[\"esc\"]}")
	modified, err := json.Marshal(values)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, modified, 0600); err != nil {
		t.Fatal(err)
	}
	for _, sort := range []string{"desc", "asc"} {
		cfg.SortDirection = sort
		if err := SaveConfig(cfg); err != nil {
			t.Fatalf("unrelated preference save: %v", err)
		}
		if len(cfg.Keybindings) != 1 || cfg.Keybindings["detail.comment"][0] != "x" {
			t.Fatalf("unvalidated external bindings were activated: %+v", cfg.Keybindings)
		}
		saved, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(saved, &values); err != nil {
			t.Fatal(err)
		}
		var actual map[string][]string
		if err := json.Unmarshal(values["keybindings"], &actual); err != nil {
			t.Fatal(err)
		}
		if len(actual) != 2 || actual["navigation.down"][0] != "esc" || actual["navigation.back"][0] != "esc" {
			t.Fatalf("external keys overwritten: %s", saved)
		}
	}
}
