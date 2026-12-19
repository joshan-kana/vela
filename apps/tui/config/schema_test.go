package config

import (
	"encoding/json"
	"os"
	"testing"
)

func TestSettingsSchemaMatchesConfiguration(t *testing.T) {
	generated, err := SettingsSchema()
	if err != nil {
		t.Fatal(err)
	}
	committed, err := os.ReadFile("settings.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	if !sameConfigValue(generated, committed) {
		t.Fatal("settings schema is stale: regenerate using go run ./cmd/settings-schema")
	}
	var schema struct {
		Properties map[string]json.RawMessage `json:"properties"`
	}
	if err := json.Unmarshal(generated, &schema); err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"token", "url", "servers", "filepicker_last_dir", "favorite_views"} {
		if _, present := schema.Properties[forbidden]; present {
			t.Fatalf("private or mutable state %q exposed as managed preference", forbidden)
		}
	}
}
