package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestIssueFieldModeMigratesWithoutLosingSavedColumns(t *testing.T) {
	for _, tc := range []struct {
		name string
		file string
		want string
	}{
		{"new installation", "", "auto"},
		{"legacy default list explicitly present", "{\"fields\":[\"ID\",\"Summary\",\"Project\",\"Updated\"]}", "manual"},
		{"legacy customized list", "{\"fields\":[\"Summary\",\"ID\",\"Priority\"]}", "manual"},
		{"legacy fields absent", "{\"page_size\":30}", "auto"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
			if tc.file != "" {
				path, err := ConfigPath()
				if err != nil {
					t.Fatal(err)
				}
				if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(tc.file), 0600); err != nil {
					t.Fatal(err)
				}
			}
			cfg, err := LoadConfig()
			if err != nil {
				t.Fatal(err)
			}
			if cfg.FieldsMode != tc.want || cfg.AutoIssueFields() != (tc.want == "auto") {
				t.Fatalf("migration mode = %q, auto=%t, wanted %q", cfg.FieldsMode, cfg.AutoIssueFields(), tc.want)
			}
			path, _ := ConfigPath()
			onDisk, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			var stored Config
			if err := json.Unmarshal(onDisk, &stored); err != nil {
				t.Fatal(err)
			}
			if stored.FieldsMode != tc.want || len(stored.Fields) == 0 {
				t.Fatalf("normalized mode = %q fields = %v", stored.FieldsMode, stored.Fields)
			}
			again, err := LoadConfig()
			if err != nil || again.FieldsMode != tc.want {
				t.Fatalf("mode changed after reload: %+v, %v", again, err)
			}
		})
	}
}

func TestIssueFieldModeRespectsManagedAndLocalExplicitChoices(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg, err := LoadConfig()
	if err != nil || !cfg.AutoIssueFields() {
		t.Fatalf("new install must select automatic columns: %v", err)
	}
	cfg.FieldsMode = "manual"
	cfg.Fields = append([]string(nil), DefaultFields...)
	if err := SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	again, err := LoadConfig()
	if err != nil || again.AutoIssueFields() || !reflect.DeepEqual(again.Fields, DefaultFields) {
		t.Fatalf("explicitly chosen defaults were lost: %+v, %v", again, err)
	}
	again.FieldsMode = "auto"
	if err := SaveConfig(again); err != nil {
		t.Fatal(err)
	}
	again, err = LoadConfig()
	if err != nil || !again.AutoIssueFields() {
		t.Fatalf("cannot re-enable automatic columns: %+v, %v", again, err)
	}
	writeManaged(t, "{\"fields\":[\"ID\",\"Summary\",\"Project\",\"Updated\"]}")
	managed, err := LoadConfig()
	if err != nil || managed.AutoIssueFields() {
		t.Fatalf("declaratively selected default columns were overridden: %+v, %v", managed, err)
	}
	writeManaged(t, "{\"fields_mode\":\"manual\"}")
	managed, err = LoadConfig()
	if err != nil || managed.AutoIssueFields() {
		t.Fatalf("declarative manual setting ignored: %+v, %v", managed, err)
	}
	writeManaged(t, "{\"fields_mode\":\"auto\"}")
	managed, err = LoadConfig()
	if err != nil || !managed.AutoIssueFields() {
		t.Fatalf("declarative auto setting ignored: %+v, %v", managed, err)
	}
	writeManaged(t, "{\"fields_mode\":\"unknown\"}")
	if _, err := LoadConfig(); err == nil {
		t.Fatal("invalid declarative field mode was accepted")
	}
}
